package services

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type OrderDeps struct {
	Orders      ports.OrderRepository
	Catalogs    ports.CatalogRepository
	Users       ports.UserRepository
	Attachments ports.AttachmentRepository
	Storage     ports.FileStorage // nil = Storage no configurado
	Notifier    ports.NotificationService
	Clock       ports.Clock
	// SyncNotifications manda los avisos antes de responder (tests). Por defecto
	// van en segundo plano para no demorar la respuesta.
	SyncNotifications bool
}

type orderService struct {
	d      OrderDeps
	photos *attachmentStore
}

func NewOrderService(d OrderDeps) ports.OrderService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &orderService{d: d, photos: newAttachmentStore(d.Attachments, d.Storage, d.Clock)}
}

func (s *orderService) List(ctx context.Context, p domain.Principal, f domain.OrderFilter, q domain.PageQuery) (domain.Page[domain.Order], error) {
	if err := p.RequireHotel(); err != nil {
		return domain.Page[domain.Order]{}, err
	}
	if p.Role == domain.RoleApplicant {
		f.ApplicantID = p.UserID
	}
	if q.Limit > 500 {
		q.Limit = 500
	}
	if strings.EqualFold(f.AssignedTo, "me") {
		f.AssignedTo = p.UserID
	}
	if f.Status != "" && !strings.EqualFold(f.Status, "ALL") && !domain.OrderStatus(strings.ToUpper(f.Status)).Valid() {
		return domain.Page[domain.Order]{}, domain.FieldError("status", "estado inválido")
	}
	page, err := s.d.Orders.List(ctx, p.HotelID, f, q)
	if err != nil {
		return page, err
	}
	s.attachPhotos(ctx, p.HotelID, page.Items)
	return page, nil
}

func (s *orderService) attachPhotos(ctx context.Context, hotelID string, orders []domain.Order) {
	ids := make([]string, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	byOwner := s.photos.photos(ctx, hotelID, domain.OwnerOrder, ids)
	for i := range orders {
		orders[i].Photos = byOwner[orders[i].ID]
		if orders[i].Photos == nil {
			orders[i].Photos = []domain.Attachment{}
		}
	}
}

// visible devuelve la orden si el usuario puede verla. Un APPLICANT solo ve las
// suyas; para el resto responde 404 (no revela que existe).
func (s *orderService) visible(ctx context.Context, p domain.Principal, id string) (*domain.Order, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	o, err := s.d.Orders.Get(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	if p.Role == domain.RoleApplicant && (o.ApplicantID == nil || *o.ApplicantID != p.UserID) {
		return nil, domain.NotFound("orden no encontrada")
	}
	return o, nil
}

func (s *orderService) Get(ctx context.Context, p domain.Principal, id string) (*domain.Order, error) {
	o, err := s.visible(ctx, p, id)
	if err != nil {
		return nil, err
	}
	list := []domain.Order{*o}
	s.attachPhotos(ctx, p.HotelID, list)
	return &list[0], nil
}

func (s *orderService) Events(ctx context.Context, p domain.Principal, id string) ([]domain.OrderEvent, error) {
	if _, err := s.visible(ctx, p, id); err != nil {
		return nil, err
	}
	return s.d.Orders.ListEvents(ctx, p.HotelID, id)
}

func (s *orderService) AddPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error) {
	if _, err := s.visible(ctx, p, id); err != nil {
		return nil, err
	}
	return s.photos.save(ctx, p.HotelID, domain.OwnerOrder, id, p.UserID, data)
}

func (s *orderService) Create(ctx context.Context, p domain.Principal, req domain.CreateOrderRequest) (*domain.Order, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	staff := p.IsStaff()
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		return nil, domain.FieldError("description", "la descripción de la incidencia es obligatoria")
	}
	if len(desc) > 4000 || len(req.Observations) > 4000 {
		return nil, domain.FieldError("description", "el texto es demasiado largo (máximo 4000 caracteres)")
	}
	prio := domain.PriorityMedium
	if req.Priority != "" {
		var ok bool
		if prio, ok = domain.ParsePriority(req.Priority); !ok {
			return nil, domain.FieldError("priority", "prioridad inválida: usá ALTA, MEDIA o BAJA")
		}
	}
	status := domain.StatusPending
	if req.Status != "" && staff {
		status = domain.OrderStatus(strings.ToUpper(req.Status))
		if !status.Valid() {
			return nil, domain.FieldError("status", "estado inválido")
		}
	}
	place, err := s.resolvePlace(ctx, p.HotelID, req.SectorID, req.PlaceDetail, req.Location)
	if err != nil {
		return nil, err
	}
	ftID, ftName, err := s.resolveFailureType(ctx, p.HotelID, req.FailureTypeID, req.FailureType)
	if err != nil {
		return nil, err
	}
	var assignee *assignment
	if req.AssignedToID != nil || (req.OperatorName != nil && strings.TrimSpace(*req.OperatorName) != "") {
		if !staff {
			return nil, domain.Forbidden("solo mantenimiento puede asignar un técnico")
		}
		if assignee, err = s.resolveAssignee(ctx, p, req.AssignedToID, req.OperatorName); err != nil {
			return nil, err
		}
	}
	actor, err := s.d.Users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	var photo []byte
	if req.PhotoBase64 != nil && strings.TrimSpace(*req.PhotoBase64) != "" {
		if photo, err = domain.DecodeDataURL(*req.PhotoBase64); err != nil {
			return nil, err
		}
		if _, err := domain.DetectImageType(photo); err != nil {
			return nil, err
		}
	}

	applicantName := strings.TrimSpace(req.ApplicantName)
	if applicantName == "" || !staff {
		// un solicitante no puede cargar órdenes a nombre de otro
		if applicantName == "" || !strings.HasPrefix(strings.ToLower(applicantName), strings.ToLower(actor.Name)) {
			applicantName = actor.Name
		}
	}
	if req.RoomOutOfService && !staff {
		return nil, domain.Forbidden("solo mantenimiento puede marcar la habitación fuera de servicio")
	}
	userID := p.UserID
	n := domain.NewOrder{
		ID: uuid.NewString(), HotelID: p.HotelID, CreatedAt: s.d.Clock().UTC(), Status: status, Priority: prio,
		SectorID: place.sectorID, PlaceDetail: place.detail, Location: place.location,
		FailureTypeID: ftID, FailureType: ftName, Description: desc, Observations: strings.TrimSpace(req.Observations),
		ApplicantID: &userID, ApplicantName: applicantName, ActorID: p.UserID, ActorName: actor.Name,
		RoomOutOfService: req.RoomOutOfService,
	}
	if assignee != nil && !assignee.clear {
		n.AssignedToID, n.OperatorName = &assignee.id, &assignee.name
	}
	if photo != nil && !s.photos.enabled() {
		// Compatibilidad: sin Storage configurado la foto queda como antes.
		slog.WarnContext(ctx, "Storage no configurado: la foto se guarda en la base (modo compatibilidad)")
		b64 := strings.TrimSpace(*req.PhotoBase64)
		n.PhotoBase64 = &b64
	}
	order, err := s.d.Orders.Create(ctx, n)
	if err != nil {
		return nil, err
	}
	order.Photos = []domain.Attachment{}
	if photo != nil && s.photos.enabled() {
		if att, err := s.photos.save(ctx, p.HotelID, domain.OwnerOrder, order.ID, p.UserID, photo); err != nil {
			// la orden ya está creada: no se falla el pedido (un reintento la duplicaría)
			slog.ErrorContext(ctx, "no se pudo guardar la foto de la orden", "err", err, "order_id", order.ID)
		} else {
			order.Photos = append(order.Photos, *att)
		}
	}
	s.notify(ctx, func(c context.Context) error { return s.d.Notifier.NotifyOrderCreated(c, p.HotelID, *order) })
	return order, nil
}

func (s *orderService) UpdateStatus(ctx context.Context, p domain.Principal, id string, req domain.UpdateOrderStatusRequest) (*domain.Order, error) {
	if err := p.RequireInHotel(domain.RoleAdmin, domain.RoleTechnician); err != nil {
		return nil, err
	}
	status := domain.OrderStatus(strings.ToUpper(strings.TrimSpace(req.Status)))
	if !status.Valid() {
		return nil, domain.FieldError("status", "estado inválido: usá PENDING, IN_PROGRESS, RESOLVED o REJECTED")
	}
	var assignee *assignment
	if req.AssignedToID != nil || strings.TrimSpace(req.OperatorName) != "" {
		var err error
		op := req.OperatorName
		if assignee, err = s.resolveAssignee(ctx, p, req.AssignedToID, &op); err != nil {
			return nil, err
		}
	}
	comment := strings.TrimSpace(req.Comment)
	if len(comment) > 2000 {
		return nil, domain.FieldError("comment", "el comentario es demasiado largo")
	}
	actor, err := s.d.Users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	var resolved, assigned bool
	order, err := s.d.Orders.Update(ctx, p.HotelID, id, func(cur domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error) {
		now := s.d.Clock().UTC()
		patch := &domain.OrderPatch{UpdatedAt: now}
		var events []domain.NewOrderEvent
		ev := func(e domain.NewOrderEvent) {
			e.ActorID, e.ActorName, e.CreatedAt = p.UserID, actor.Name, now
			events = append(events, e)
		}
		if cur.Status != status {
			from, to := cur.Status, status
			patch.Status = &to
			if status == domain.StatusResolved {
				patch.ResolvedAt, resolved = &now, true
			} else if cur.Status == domain.StatusResolved {
				patch.ClearResolvedAt = true
			}
			ev(domain.NewOrderEvent{Kind: domain.EventStatusChanged, FromStatus: &from, ToStatus: &to})
		}
		if e, ok := assignee.apply(cur, patch); ok {
			ev(e)
			assigned = !assignee.clear
		}
		if comment != "" {
			ev(domain.NewOrderEvent{Kind: domain.EventComment, Comment: &comment})
		}
		if len(events) == 0 {
			return nil, nil, nil
		}
		return patch, events, nil
	})
	if err != nil {
		return nil, err
	}
	if resolved {
		s.notify(ctx, func(c context.Context) error { return s.d.Notifier.NotifyOrderResolved(c, p.HotelID, p.UserID, *order) })
	}
	if assigned {
		s.notify(ctx, func(c context.Context) error { return s.d.Notifier.NotifyOrderAssigned(c, p.HotelID, p.UserID, *order) })
	}
	return order, nil
}

func (s *orderService) Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateOrderRequest) (*domain.Order, error) {
	if _, err := s.visible(ctx, p, id); err != nil {
		return nil, err
	}
	staff := p.IsStaff()
	var status *domain.OrderStatus
	if req.Status != "" {
		st := domain.OrderStatus(strings.ToUpper(req.Status))
		if !st.Valid() {
			return nil, domain.FieldError("status", "estado inválido")
		}
		if !staff && st != domain.StatusRejected && st != domain.StatusPending {
			return nil, domain.Forbidden("solo podés cancelar tu orden")
		}
		status = &st
	}
	var prio *domain.Priority
	if req.Priority != "" {
		pr, ok := domain.ParsePriority(req.Priority)
		if !ok {
			return nil, domain.FieldError("priority", "prioridad inválida: usá ALTA, MEDIA o BAJA")
		}
		prio = &pr
	}
	var place *placeRef
	if req.SectorID != nil || strings.TrimSpace(req.Location) != "" {
		var err error
		if place, err = s.resolvePlace(ctx, p.HotelID, req.SectorID, req.PlaceDetail, req.Location); err != nil {
			return nil, err
		}
	}
	var ftID *string
	var ftName *string
	if req.FailureTypeID != nil || strings.TrimSpace(req.FailureType) != "" {
		id, name, err := s.resolveFailureType(ctx, p.HotelID, req.FailureTypeID, req.FailureType)
		if err != nil {
			return nil, err
		}
		ftID, ftName = id, &name
	}
	if req.RoomOutOfService != nil && !staff {
		return nil, domain.Forbidden("solo mantenimiento puede marcar la habitación fuera de servicio")
	}
	var assignee *assignment
	if req.AssignedToID != nil || req.OperatorName != nil {
		if !staff {
			return nil, domain.Forbidden("solo mantenimiento puede asignar un técnico")
		}
		var err error
		if assignee, err = s.resolveAssignee(ctx, p, req.AssignedToID, req.OperatorName); err != nil {
			return nil, err
		}
	}
	var photo []byte
	if req.PhotoBase64 != nil && strings.TrimSpace(*req.PhotoBase64) != "" {
		var err error
		if photo, err = domain.DecodeDataURL(*req.PhotoBase64); err != nil {
			return nil, err
		}
		if _, err := domain.DetectImageType(photo); err != nil {
			return nil, err
		}
	}
	actor, err := s.d.Users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}

	var resolved, assigned bool
	order, err := s.d.Orders.Update(ctx, p.HotelID, id, func(cur domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error) {
		if !staff && cur.Status != domain.StatusPending {
			return nil, nil, domain.Forbidden("solo podés modificar una orden mientras está pendiente")
		}
		now := s.d.Clock().UTC()
		patch := &domain.OrderPatch{UpdatedAt: now}
		var events []domain.NewOrderEvent
		ev := func(e domain.NewOrderEvent) {
			e.ActorID, e.ActorName, e.CreatedAt = p.UserID, actor.Name, now
			events = append(events, e)
		}
		var edited []string
		setText := func(dst **string, v string, cur string, label string) {
			if v = strings.TrimSpace(v); v != "" && v != cur {
				*dst = &v
				edited = append(edited, label)
			}
		}
		setText(&patch.Description, req.Description, cur.Description, "descripción")
		setText(&patch.Observations, req.Observations, cur.Observations, "observaciones")
		if staff {
			setText(&patch.ApplicantName, req.ApplicantName, cur.ApplicantName, "solicitante")
		}
		if prio != nil && *prio != cur.Priority {
			patch.Priority = prio
			edited = append(edited, "prioridad")
		}
		if place != nil && place.location != cur.Location {
			patch.SectorID, patch.PlaceDetail, patch.Location = place.sectorID, place.detail, &place.location
			patch.ClearPlace = place.detail == nil
			edited = append(edited, "ubicación")
		}
		if ftName != nil && *ftName != cur.FailureType {
			patch.FailureTypeID, patch.FailureType = ftID, ftName
			edited = append(edited, "tipo de falla")
		}
		if photo != nil && !s.photos.enabled() {
			b64 := strings.TrimSpace(*req.PhotoBase64)
			patch.PhotoBase64 = &b64
			edited = append(edited, "foto")
		}
		if req.RoomOutOfService != nil && *req.RoomOutOfService != cur.RoomOutOfService {
			v := *req.RoomOutOfService
			patch.RoomOutOfService = &v
			if v {
				edited = append(edited, "habitación fuera de servicio")
			} else {
				edited = append(edited, "habitación habilitada")
			}
		}
		if len(edited) > 0 {
			c := "Cambió " + strings.Join(edited, ", ")
			ev(domain.NewOrderEvent{Kind: domain.EventEdited, Comment: &c})
		}
		if status != nil && *status != cur.Status {
			from, to := cur.Status, *status
			patch.Status = &to
			if to == domain.StatusResolved {
				patch.ResolvedAt, resolved = &now, true
			} else if from == domain.StatusResolved {
				patch.ClearResolvedAt = true
			}
			ev(domain.NewOrderEvent{Kind: domain.EventStatusChanged, FromStatus: &from, ToStatus: &to})
		}
		if e, ok := assignee.apply(cur, patch); ok {
			ev(e)
			assigned = !assignee.clear
		}
		if len(events) == 0 {
			return nil, nil, nil
		}
		return patch, events, nil
	})
	if err != nil {
		return nil, err
	}
	order.Photos = []domain.Attachment{}
	if photo != nil && s.photos.enabled() {
		if _, err := s.photos.save(ctx, p.HotelID, domain.OwnerOrder, order.ID, p.UserID, photo); err != nil {
			return nil, err
		}
	}
	list := []domain.Order{*order}
	s.attachPhotos(ctx, p.HotelID, list)
	order = &list[0]
	if resolved {
		s.notify(ctx, func(c context.Context) error { return s.d.Notifier.NotifyOrderResolved(c, p.HotelID, p.UserID, *order) })
	}
	if assigned {
		s.notify(ctx, func(c context.Context) error { return s.d.Notifier.NotifyOrderAssigned(c, p.HotelID, p.UserID, *order) })
	}
	return order, nil
}

// ── Resolución de referencias ───────────────────────────────────────────────

type placeRef struct {
	sectorID *string
	detail   *string
	location string
}

// resolvePlace acepta sectorId + placeDetail (nuevo) o location "Sector - detalle"
// (front actual). Si el sector del texto no existe en el catálogo, se conserva
// el texto sin sector_id.
func (s *orderService) resolvePlace(ctx context.Context, hotelID string, sectorID, placeDetail *string, location string) (*placeRef, error) {
	if sectorID != nil && *sectorID != "" {
		sec, err := s.d.Catalogs.GetByID(ctx, domain.CatalogSector, hotelID, *sectorID)
		if err != nil {
			if domain.IsKind(err, domain.KindNotFound) {
				return nil, domain.FieldError("sectorId", "el sector no existe")
			}
			return nil, err
		}
		detail := trimPtr(placeDetail)
		return &placeRef{sectorID: &sec.ID, detail: detail, location: domain.BuildLocation(sec.Name, detail)}, nil
	}
	location = strings.TrimSpace(location)
	if location == "" {
		return nil, domain.FieldError("location", "la ubicación es obligatoria")
	}
	if len(location) > 255 {
		return nil, domain.FieldError("location", "la ubicación es demasiado larga")
	}
	name, detail := domain.ParseLocation(location)
	sec, err := s.d.Catalogs.FindByName(ctx, domain.CatalogSector, hotelID, name)
	if err != nil {
		if domain.IsKind(err, domain.KindNotFound) {
			return &placeRef{location: location, detail: detail}, nil
		}
		return nil, err
	}
	return &placeRef{sectorID: &sec.ID, detail: detail, location: domain.BuildLocation(sec.Name, detail)}, nil
}

func (s *orderService) resolveFailureType(ctx context.Context, hotelID string, id *string, name string) (*string, string, error) {
	if id != nil && *id != "" {
		ft, err := s.d.Catalogs.GetByID(ctx, domain.CatalogFailureType, hotelID, *id)
		if err != nil {
			if domain.IsKind(err, domain.KindNotFound) {
				return nil, "", domain.FieldError("failureTypeId", "el tipo de falla no existe")
			}
			return nil, "", err
		}
		return &ft.ID, ft.Name, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", nil
	}
	ft, err := s.d.Catalogs.FindByName(ctx, domain.CatalogFailureType, hotelID, name)
	if err != nil {
		if domain.IsKind(err, domain.KindNotFound) {
			return nil, name, nil
		}
		return nil, "", err
	}
	return &ft.ID, ft.Name, nil
}

type assignment struct {
	id, name string
	clear    bool
}

// assignable: las órdenes se asignan a técnicos. Un admin solo puede quedar
// asignado si se la toma él mismo (al pasarla a «En proceso»).
func assignable(p domain.Principal, u domain.User) bool {
	return u.Active && (u.Role == domain.RoleTechnician || (u.Role == domain.RoleAdmin && u.ID == p.UserID))
}

// resolveAssignee: assignedToId (nuevo) o operatorName (front actual). "" saca la asignación.
func (s *orderService) resolveAssignee(ctx context.Context, p domain.Principal, id, name *string) (*assignment, error) {
	if id != nil {
		if *id == "" {
			return &assignment{clear: true}, nil
		}
		u, err := s.d.Users.GetInHotel(ctx, p.HotelID, *id)
		if err != nil || !assignable(p, *u) {
			return nil, domain.FieldError("assignedToId", "el técnico no existe en este hotel")
		}
		return &assignment{id: u.ID, name: u.Name}, nil
	}
	n := strings.TrimSpace(*name)
	if n == "" {
		return &assignment{clear: true}, nil
	}
	users, err := s.d.Users.FindByNameInHotel(ctx, p.HotelID, n)
	if err != nil {
		return nil, err
	}
	var staff []domain.User
	for _, u := range users {
		if assignable(p, u) {
			staff = append(staff, u)
		}
	}
	switch len(staff) {
	case 1:
		return &assignment{id: staff[0].ID, name: staff[0].Name}, nil
	case 0:
		return nil, domain.FieldError("operatorName", "no hay un técnico con ese nombre en este hotel")
	}
	return nil, domain.FieldError("operatorName", "hay más de un técnico con ese nombre: usá assignedToId")
}

// apply agrega la asignación al patch si cambia y devuelve el evento ASSIGNED.
func (a *assignment) apply(cur domain.Order, patch *domain.OrderPatch) (domain.NewOrderEvent, bool) {
	if a == nil {
		return domain.NewOrderEvent{}, false
	}
	if a.clear {
		if cur.AssignedToID == nil && (cur.OperatorName == nil || *cur.OperatorName == "") {
			return domain.NewOrderEvent{}, false
		}
		patch.ClearAssignment = true
		return domain.NewOrderEvent{Kind: domain.EventAssigned}, true
	}
	if cur.AssignedToID != nil && *cur.AssignedToID == a.id {
		return domain.NewOrderEvent{}, false
	}
	id, name := a.id, a.name
	patch.AssignedToID, patch.OperatorName = &id, &name
	return domain.NewOrderEvent{Kind: domain.EventAssigned, AssignedToID: &id}, true
}

// notify manda un aviso sin bloquear la respuesta (salvo SyncNotifications).
func (s *orderService) notify(ctx context.Context, fn func(context.Context) error) {
	if s.d.Notifier == nil {
		return
	}
	run := func(c context.Context) {
		if err := fn(c); err != nil {
			slog.ErrorContext(c, "no se pudo enviar la notificación push", "err", err)
		}
	}
	if s.d.SyncNotifications {
		run(ctx)
		return
	}
	go func() {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		run(c)
	}()
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

func itoa(n int) string { return strconv.Itoa(n) }
