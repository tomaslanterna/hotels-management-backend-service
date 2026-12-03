package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// maxRunAge: un control se puede cargar hasta 7 días después (sincronización offline).
const maxRunAge = 7 * 24 * time.Hour

type ControlDeps struct {
	Controls    ports.ControlRepository
	Equipment   ports.EquipmentRepository
	Catalogs    ports.CatalogRepository
	Hotels      ports.HotelRepository
	Attachments ports.AttachmentRepository
	Storage     ports.FileStorage
	Clock       ports.Clock
}

// controlService: check list diario, rutina de agua caliente, estándares y
// equipos. Lo usan técnicos y administradores; los ítems y equipos los edita ADMIN.
type controlService struct {
	d      ControlDeps
	photos *attachmentStore
}

func NewControlService(d ControlDeps) ports.ControlService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &controlService{d: d, photos: newAttachmentStore(d.Attachments, d.Storage, d.Clock)}
}

func requireStaff(p domain.Principal) error {
	return p.RequireInHotel(domain.RoleAdmin, domain.RoleTechnician)
}

func optionalType(s string) (domain.ControlType, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	return domain.ParseControlType(s)
}

func (s *controlService) Templates(ctx context.Context, p domain.Principal, t string, includeInactive bool) ([]domain.ControlTemplate, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	ct, err := optionalType(t)
	if err != nil {
		return nil, err
	}
	return s.d.Controls.ListTemplates(ctx, p.HotelID, ct, includeInactive && p.Has(domain.RoleAdmin))
}

func (s *controlService) Standards(ctx context.Context, p domain.Principal) ([]domain.Standard, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	templates, err := s.d.Controls.ListTemplates(ctx, p.HotelID, "", false)
	if err != nil {
		return nil, err
	}
	out := []domain.Standard{}
	for _, t := range templates {
		for _, i := range t.Items {
			if i.Kind != domain.ItemKindNumber {
				continue
			}
			out = append(out, domain.Standard{
				ItemID: i.ID, TemplateID: t.ID, TemplateType: t.Type, TemplateName: t.Name, Section: i.Section,
				Key: i.Key, Label: i.Label, Unit: i.Unit, NormalMin: i.NormalMin, NormalMax: i.NormalMax,
			})
		}
	}
	return out, nil
}

func (s *controlService) UpdateItem(ctx context.Context, p domain.Principal, id string, req domain.UpdateControlItemRequest) (*domain.ControlTemplateItem, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	return s.d.Controls.UpdateItem(ctx, p.HotelID, id, req.Apply)
}

func (s *controlService) ListRuns(ctx context.Context, p domain.Principal, t, from, to string, withValues bool, q domain.PageQuery) (domain.Page[domain.ControlRun], error) {
	f := domain.ControlRunFilter{WithValues: withValues}
	if err := requireStaff(p); err != nil {
		return domain.Page[domain.ControlRun]{}, err
	}
	var err error
	if f.Type, err = optionalType(t); err != nil {
		return domain.Page[domain.ControlRun]{}, err
	}
	if from != "" {
		d, err := domain.ParseDate("from", from)
		if err != nil {
			return domain.Page[domain.ControlRun]{}, err
		}
		f.From = &d
	}
	if to != "" {
		d, err := domain.ParseDate("to", to)
		if err != nil {
			return domain.Page[domain.ControlRun]{}, err
		}
		f.To = &d
	}
	q.Limit = q.LimitOr(50, 200)
	return s.d.Controls.ListRuns(ctx, p.HotelID, f, q)
}

func (s *controlService) LatestRun(ctx context.Context, p domain.Principal, t string) (*domain.ControlRun, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	ct, err := domain.ParseControlType(t)
	if err != nil {
		return nil, err
	}
	run, err := s.d.Controls.LatestRun(ctx, p.HotelID, ct)
	if err != nil || run == nil {
		return nil, err
	}
	s.attachPhotos(ctx, p.HotelID, run)
	return run, nil
}

func (s *controlService) GetRun(ctx context.Context, p domain.Principal, id string) (*domain.ControlRun, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	run, err := s.d.Controls.GetRun(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	s.attachPhotos(ctx, p.HotelID, run)
	return run, nil
}

func (s *controlService) attachPhotos(ctx context.Context, hotelID string, run *domain.ControlRun) {
	run.Photos = s.photos.photos(ctx, hotelID, domain.OwnerControlRun, []string{run.ID})[run.ID]
	if run.Photos == nil {
		run.Photos = []domain.Attachment{}
	}
}

func (s *controlService) CreateRun(ctx context.Context, p domain.Principal, req domain.CreateControlRunRequest) (*domain.ControlRun, bool, error) {
	if err := requireStaff(p); err != nil {
		return nil, false, err
	}
	id, err := uuid.Parse(strings.TrimSpace(req.ID))
	if err != nil {
		return nil, false, domain.FieldError("id", "el id tiene que ser un UUID generado por el cliente")
	}
	runID := id.String()

	// Reintento: si ya está guardado, se devuelve tal cual (sin volver a validar).
	if existing, err := s.d.Controls.GetRun(ctx, p.HotelID, runID); err == nil {
		s.attachPhotos(ctx, p.HotelID, existing)
		return existing, false, nil
	} else if !domain.IsKind(err, domain.KindNotFound) {
		return nil, false, err
	}

	tpl, err := s.template(ctx, p.HotelID, req)
	if err != nil {
		return nil, false, err
	}
	hotel, err := s.d.Hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, false, err
	}
	now := s.d.Clock()
	performed := now
	if req.PerformedAt != nil {
		performed = *req.PerformedAt
		if performed.After(now.Add(5*time.Minute)) || performed.Before(now.Add(-maxRunAge)) {
			return nil, false, domain.FieldError("performedAt", "la fecha del control tiene que ser de los últimos 7 días")
		}
	}
	shift := domain.ShiftAt(performed.In(hotel.Location()))
	if req.Shift != "" {
		if shift, err = domain.ParseShift(req.Shift); err != nil {
			return nil, false, err
		}
	}
	var notes *string
	if req.Notes != nil {
		if n := strings.TrimSpace(*req.Notes); n != "" {
			if len(n) > 2000 {
				return nil, false, domain.FieldError("notes", "las observaciones pueden tener hasta 2000 caracteres")
			}
			notes = &n
		}
	}
	values, err := domain.BuildValues(tpl.Items, req.Values)
	if err != nil {
		return nil, false, err
	}
	created, err := s.d.Controls.CreateRun(ctx, domain.NewControlRun{
		ID: runID, HotelID: p.HotelID, TemplateID: tpl.ID, TemplateVersion: tpl.Version, OperatorID: p.UserID,
		Shift: shift, PerformedAt: performed.UTC(), LocalDate: hotel.LocalDate(performed), Notes: notes, Values: values,
	})
	if err != nil {
		return nil, false, err
	}
	run, err := s.d.Controls.GetRun(ctx, p.HotelID, runID)
	if err != nil {
		return nil, false, err
	}
	s.attachPhotos(ctx, p.HotelID, run)
	return run, created, nil
}

// template busca la plantilla activa por id o por tipo.
func (s *controlService) template(ctx context.Context, hotelID string, req domain.CreateControlRunRequest) (*domain.ControlTemplate, error) {
	if req.TemplateID != nil && *req.TemplateID != "" {
		t, err := s.d.Controls.GetTemplate(ctx, hotelID, *req.TemplateID)
		if domain.IsKind(err, domain.KindNotFound) || (err == nil && !t.Active) {
			return nil, domain.FieldError("templateId", "la plantilla no existe o está inactiva")
		}
		return t, err
	}
	ct, err := domain.ParseControlType(req.Type)
	if err != nil {
		return nil, err
	}
	list, err := s.d.Controls.ListTemplates(ctx, hotelID, ct, false)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.FieldError("type", "el hotel no tiene una plantilla activa de ese tipo")
	}
	return &list[0], nil
}

func (s *controlService) AddRunPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	if _, err := s.d.Controls.GetRun(ctx, p.HotelID, id); err != nil {
		return nil, err
	}
	return s.photos.save(ctx, p.HotelID, domain.OwnerControlRun, id, p.UserID, data)
}

// ── Equipos ─────────────────────────────────────────────────────────────────

func (s *controlService) ListEquipment(ctx context.Context, p domain.Principal, includeInactive bool) ([]domain.Equipment, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	return s.d.Equipment.List(ctx, p.HotelID, includeInactive)
}

func (s *controlService) checkSector(ctx context.Context, hotelID string, req domain.EquipmentRequest) error {
	if req.SectorID.Value == nil {
		return nil
	}
	_, err := s.d.Catalogs.GetByID(ctx, domain.CatalogSector, hotelID, *req.SectorID.Value)
	if domain.IsKind(err, domain.KindNotFound) {
		return domain.FieldError("sectorId", "el sector no existe")
	}
	return err
}

func (s *controlService) CreateEquipment(ctx context.Context, p domain.Principal, req domain.EquipmentRequest) (*domain.Equipment, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	if err := req.Validate(true); err != nil {
		return nil, err
	}
	if err := s.checkSector(ctx, p.HotelID, req); err != nil {
		return nil, err
	}
	return s.d.Equipment.Create(ctx, p.HotelID, req)
}

func (s *controlService) UpdateEquipment(ctx context.Context, p domain.Principal, id string, req domain.EquipmentRequest) (*domain.Equipment, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	if err := req.Validate(false); err != nil {
		return nil, err
	}
	if err := s.checkSector(ctx, p.HotelID, req); err != nil {
		return nil, err
	}
	return s.d.Equipment.Update(ctx, p.HotelID, id, req)
}
