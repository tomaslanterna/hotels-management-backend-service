package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// maxLogbookAge: una novedad se puede cargar hasta 30 días después.
const maxLogbookAge = 30 * 24 * time.Hour

type LogbookDeps struct {
	Entries     ports.LogbookRepository
	Catalogs    ports.CatalogRepository
	Hotels      ports.HotelRepository
	Attachments ports.AttachmentRepository
	Storage     ports.FileStorage
	Clock       ports.Clock
}

// logbookService: libro de novedades (técnicos y administradores).
type logbookService struct {
	d      LogbookDeps
	photos *attachmentStore
}

func NewLogbookService(d LogbookDeps) ports.LogbookService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &logbookService{d: d, photos: newAttachmentStore(d.Attachments, d.Storage, d.Clock)}
}

func (s *logbookService) withPhotos(ctx context.Context, hotelID string, entries []domain.LogbookEntry) {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	byOwner := s.photos.photos(ctx, hotelID, domain.OwnerLogbook, ids)
	for i := range entries {
		entries[i].Photos = byOwner[entries[i].ID]
		if entries[i].Photos == nil {
			entries[i].Photos = []domain.Attachment{}
		}
	}
}

// Leer el libro (List y Get) es para todos los roles del hotel: el solicitante
// lo ve en solo lectura. Anotar, resolver y subir fotos es del equipo de mantenimiento.
func (s *logbookService) List(ctx context.Context, p domain.Principal, lq ports.LogbookQuery, q domain.PageQuery) (domain.Page[domain.LogbookEntry], error) {
	empty := domain.Page[domain.LogbookEntry]{Items: []domain.LogbookEntry{}}
	if err := p.RequireHotel(); err != nil {
		return empty, err
	}
	f := domain.LogbookFilter{SectorID: strings.TrimSpace(lq.SectorID), Pending: lq.Pending}
	if name := strings.TrimSpace(lq.Sector); name != "" && !strings.EqualFold(name, "ALL") && f.SectorID == "" {
		sec, err := s.d.Catalogs.FindByName(ctx, domain.CatalogSector, p.HotelID, name)
		if domain.IsKind(err, domain.KindNotFound) {
			return empty, nil
		} else if err != nil {
			return empty, err
		}
		f.SectorID = sec.ID
	}
	for _, d := range []struct {
		field, value string
		dst          **domain.Date
	}{{"from", lq.From, &f.From}, {"to", lq.To, &f.To}} {
		if d.value == "" {
			continue
		}
		date, err := domain.ParseDate(d.field, d.value)
		if err != nil {
			return empty, err
		}
		*d.dst = &date
	}
	q.Limit = q.LimitOr(50, 200)
	page, err := s.d.Entries.List(ctx, p.HotelID, f, q)
	if err != nil {
		return page, err
	}
	s.withPhotos(ctx, p.HotelID, page.Items)
	return page, nil
}

func (s *logbookService) Get(ctx context.Context, p domain.Principal, id string) (*domain.LogbookEntry, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	e, err := s.d.Entries.Get(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	list := []domain.LogbookEntry{*e}
	s.withPhotos(ctx, p.HotelID, list)
	return &list[0], nil
}

func (s *logbookService) sector(ctx context.Context, hotelID string, req domain.CreateLogbookEntryRequest) (*string, error) {
	if req.SectorID != nil && strings.TrimSpace(*req.SectorID) != "" {
		sec, err := s.d.Catalogs.GetByID(ctx, domain.CatalogSector, hotelID, strings.TrimSpace(*req.SectorID))
		if domain.IsKind(err, domain.KindNotFound) {
			return nil, domain.FieldError("sectorId", "el sector no existe")
		} else if err != nil {
			return nil, err
		}
		return &sec.ID, nil
	}
	if name := strings.TrimSpace(req.Sector); name != "" {
		sec, err := s.d.Catalogs.FindByName(ctx, domain.CatalogSector, hotelID, name)
		if domain.IsKind(err, domain.KindNotFound) {
			return nil, domain.FieldError("sector", "el sector no existe")
		} else if err != nil {
			return nil, err
		}
		return &sec.ID, nil
	}
	return nil, nil
}

func (s *logbookService) Create(ctx context.Context, p domain.Principal, req domain.CreateLogbookEntryRequest) (*domain.LogbookEntry, bool, error) {
	if err := requireStaff(p); err != nil {
		return nil, false, err
	}
	id := uuid.NewString()
	if strings.TrimSpace(req.ID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(req.ID))
		if err != nil {
			return nil, false, domain.FieldError("id", "el id tiene que ser un UUID generado por el cliente")
		}
		id = parsed.String()
		if existing, err := s.Get(ctx, p, id); err == nil {
			return existing, false, nil
		} else if !domain.IsKind(err, domain.KindNotFound) {
			return nil, false, err
		}
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || len(text) > 4000 {
		return nil, false, domain.FieldError("text", "el texto de la novedad es obligatorio (hasta 4000 caracteres)")
	}
	place, err := domain.TrimOptional("place", req.Place, 200)
	if err != nil {
		return nil, false, err
	}
	sectorID, err := s.sector(ctx, p.HotelID, req)
	if err != nil {
		return nil, false, err
	}
	start, err := domain.ParseClock("startTime", req.StartTime)
	if err != nil {
		return nil, false, err
	}
	end, err := domain.ParseClock("endTime", req.EndTime)
	if err != nil {
		return nil, false, err
	}
	var pendingNote *string
	if req.Pending {
		if pendingNote, err = domain.TrimOptional("pendingNote", req.PendingNote, 2000); err != nil {
			return nil, false, err
		}
	}
	hotel, err := s.d.Hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, false, err
	}
	now := s.d.Clock()
	occurred := now
	if req.OccurredAt != nil {
		occurred = *req.OccurredAt
		if occurred.After(now.Add(5*time.Minute)) || occurred.Before(now.Add(-maxLogbookAge)) {
			return nil, false, domain.FieldError("occurredAt", "la fecha tiene que ser de los últimos 30 días")
		}
	}
	created, err := s.d.Entries.Create(ctx, domain.NewLogbookEntry{
		ID: id, HotelID: p.HotelID, SectorID: sectorID, Place: place, Text: text, OccurredAt: occurred.UTC(),
		LocalDate: hotel.LocalDate(occurred), StartTime: start, EndTime: end, AuthorID: p.UserID,
		Pending: req.Pending, PendingNote: pendingNote,
	})
	if err != nil {
		return nil, false, err
	}
	e, err := s.Get(ctx, p, id)
	return e, created, err
}

func (s *logbookService) Resolve(ctx context.Context, p domain.Principal, id string, req domain.ResolveLogbookEntryRequest) (*domain.LogbookEntry, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	note, err := domain.TrimOptional("note", req.Note, 2000)
	if err != nil {
		return nil, err
	}
	if err := s.d.Entries.Resolve(ctx, p.HotelID, id, p.UserID, s.d.Clock().UTC(), note); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

func (s *logbookService) AddPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	if _, err := s.d.Entries.Get(ctx, p.HotelID, id); err != nil {
		return nil, err
	}
	return s.photos.save(ctx, p.HotelID, domain.OwnerLogbook, id, p.UserID, data)
}
