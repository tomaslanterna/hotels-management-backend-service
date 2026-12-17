package services

import (
	"context"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type KenfixDeps struct {
	Kenfix      ports.KenfixRepository
	Hotels      ports.HotelRepository
	Attachments ports.AttachmentRepository
	Storage     ports.FileStorage
	Notifier    ports.NotificationService
	Clock       ports.Clock
}

// kenfixService: Ken-Fix, revisión preventiva de habitaciones. Todo el módulo
// es de ADMIN y TECHNICIAN; la configuración, el catálogo, las frecuencias y el
// uso son solo de ADMIN.
type kenfixService struct {
	d      KenfixDeps
	photos *attachmentStore
}

func NewKenfixService(d KenfixDeps) ports.KenfixService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &kenfixService{d: d, photos: newAttachmentStore(d.Attachments, d.Storage, d.Clock)}
}

const (
	kenfixMaxBulk         = 2000
	kenfixClosedDefault   = 30 // días de "Cerrados recientemente"
	kenfixMaxClosedBlocks = 500
	kenfixPushFromMinutes = 7 * 60 // el aviso diario sale desde las 7
)

func requireKenfixAdmin(p domain.Principal) error { return p.RequireInHotel(domain.RoleAdmin) }

// clock devuelve el hotel, la hora actual y el día local.
func (s *kenfixService) clock(ctx context.Context, hotelID string) (*domain.Hotel, time.Time, domain.Date, error) {
	hotel, err := s.d.Hotels.GetByID(ctx, hotelID)
	if err != nil {
		return nil, time.Time{}, "", err
	}
	now := s.d.Clock()
	return hotel, now, hotel.LocalDate(now), nil
}

func (s *kenfixService) audit(ctx context.Context, p domain.Principal, entity, id string, room *int, action, summary string) {
	if err := s.d.Kenfix.AddAudit(ctx, domain.NewKenfixAudit{
		HotelID: p.HotelID, Entity: entity, EntityID: id, Room: room, Action: action,
		Summary: truncate(summary, 1000), ActorID: p.UserID, At: s.d.Clock().UTC(),
	}); err != nil {
		slog.ErrorContext(ctx, "no se pudo guardar el log de Ken-Fix", "err", err, "entity", entity, "action", action)
	}
}

func facts(reviews []domain.KenfixReview) []domain.KenfixReviewFact {
	out := make([]domain.KenfixReviewFact, len(reviews))
	for i, r := range reviews {
		out[i] = domain.KenfixReviewFact{ID: r.ID, RoomID: r.RoomID, Date: r.Date, Status: r.Status, CreatedAt: r.CreatedAt}
	}
	return out
}

func openByRoom(blocks []domain.KenfixBlock) map[string]string {
	m := map[string]string{}
	for _, b := range blocks {
		if b.Status == domain.BlockOpen {
			m[b.RoomID] = b.ID
		}
	}
	return m
}

func applyFlags(reviews []domain.KenfixReview, c domain.KenfixComputed) {
	for i := range reviews {
		f := c.Reviews[reviews[i].ID]
		reviews[i].CountsForPlan, reviews[i].WasDue, reviews[i].SupersededBy = f.CountsForPlan, f.WasDue, f.SupersededBy
	}
}

func (s *kenfixService) withReviewPhotos(ctx context.Context, hotelID string, reviews []domain.KenfixReview) {
	ids := make([]string, len(reviews))
	for i, r := range reviews {
		ids[i] = r.ID
	}
	byOwner := s.photos.photos(ctx, hotelID, domain.OwnerKenfixReview, ids)
	for i := range reviews {
		reviews[i].Photos = byOwner[reviews[i].ID]
		if reviews[i].Photos == nil {
			reviews[i].Photos = []domain.Attachment{}
		}
	}
}

// withBlockPhotos: las fotos de un bloqueo son las de la revisión que lo abrió.
func (s *kenfixService) withBlockPhotos(ctx context.Context, hotelID string, blocks []domain.KenfixBlock) {
	var ids []string
	for _, b := range blocks {
		if b.OriginReviewID != nil {
			ids = append(ids, *b.OriginReviewID)
		}
	}
	byOwner := s.photos.photos(ctx, hotelID, domain.OwnerKenfixReview, ids)
	for i := range blocks {
		blocks[i].Photos = []domain.Attachment{}
		if o := blocks[i].OriginReviewID; o != nil && byOwner[*o] != nil {
			blocks[i].Photos = byOwner[*o]
		}
	}
}

// ── Plan ────────────────────────────────────────────────────────────────────

type kenfixState struct {
	hotel    *domain.Hotel
	now      time.Time
	today    domain.Date
	settings domain.KenfixSettings
	rooms    []domain.KenfixRoom
	reviews  []domain.KenfixReview
	open     []domain.KenfixBlock
	computed domain.KenfixComputed
}

func (s *kenfixService) load(ctx context.Context, hotelID string) (*kenfixState, error) {
	hotel, now, today, err := s.clock(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	st := &kenfixState{hotel: hotel, now: now, today: today}
	if st.settings, err = s.d.Kenfix.Settings(ctx, hotelID); err != nil {
		return nil, err
	}
	if st.rooms, err = s.d.Kenfix.Rooms(ctx, hotelID); err != nil {
		return nil, err
	}
	if st.reviews, err = s.d.Kenfix.Reviews(ctx, hotelID, ""); err != nil {
		return nil, err
	}
	if st.open, err = s.d.Kenfix.Blocks(ctx, hotelID, domain.BlockOpen, nil, kenfixMaxBulk); err != nil {
		return nil, err
	}
	st.computed = domain.ComputeKenfixPlan(today, st.settings, st.rooms, facts(st.reviews), openByRoom(st.open))
	applyFlags(st.reviews, st.computed)
	return st, nil
}

func (s *kenfixService) Plan(ctx context.Context, p domain.Principal) (*domain.KenfixPlan, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	st, err := s.load(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	vac, err := s.d.Kenfix.Vacancy(ctx, p.HotelID, st.today)
	if err != nil {
		return nil, err
	}
	s.withBlockPhotos(ctx, p.HotelID, st.open)
	usage := 0
	for _, r := range st.rooms {
		if r.UsageNights != nil {
			usage++
		}
	}
	rooms := st.computed.Rooms
	if rooms == nil {
		rooms = []domain.KenfixRoomPlan{}
	}
	return &domain.KenfixPlan{
		Today: st.today, Now: st.now.UTC(), Timezone: st.hotel.Location().String(), Settings: st.settings,
		Week: st.computed.Week, Rooms: rooms, Blocks: st.open, Vacancy: vac, UsageLoaded: usage,
	}, nil
}

func (s *kenfixService) UpdateSettings(ctx context.Context, p domain.Principal, req domain.KenfixSettingsRequest) (*domain.KenfixSettings, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	cur, err := s.d.Kenfix.Settings(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	next, err := req.Apply(cur)
	if err != nil {
		return nil, err
	}
	if err := s.d.Kenfix.SaveSettings(ctx, p.HotelID, next, p.UserID, s.d.Clock().UTC()); err != nil {
		return nil, err
	}
	s.audit(ctx, p, "SETTINGS", p.HotelID, nil, "UPDATED", "Parámetros del plan o checklist")
	out, err := s.d.Kenfix.Settings(ctx, p.HotelID)
	return &out, err
}

// ── Habitaciones ────────────────────────────────────────────────────────────

func roomsByNumber(rooms []domain.KenfixRoom) map[int]domain.KenfixRoom {
	m := make(map[int]domain.KenfixRoom, len(rooms))
	for _, r := range rooms {
		m[r.Number] = r
	}
	return m
}

func (s *kenfixService) AddRooms(ctx context.Context, p domain.Principal, req domain.KenfixRoomsRequest) (*domain.KenfixBulkResult, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	if len(req.Numbers) == 0 || len(req.Numbers) > kenfixMaxBulk {
		return nil, domain.FieldError("numbers", "mandá entre 1 y 2000 números de habitación")
	}
	res := &domain.KenfixBulkResult{Ignored: []int{}}
	var valid []int
	seen := map[int]bool{}
	for _, n := range req.Numbers {
		if !domain.ValidRoomNumber(n) {
			res.Ignored = append(res.Ignored, n)
			continue
		}
		if !seen[n] {
			seen[n] = true
			valid = append(valid, n)
		}
	}
	existing, err := s.d.Kenfix.Rooms(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	have := roomsByNumber(existing)
	newCount := 0
	for _, n := range valid {
		if _, ok := have[n]; !ok {
			newCount++
		}
	}
	if len(existing)+newCount > domain.MaxKenfixRooms {
		return nil, domain.FieldError("numbers", "el catálogo no puede tener más de 2000 habitaciones")
	}
	added, err := s.d.Kenfix.AddRooms(ctx, p.HotelID, valid)
	if err != nil {
		return nil, err
	}
	res.Applied, res.Added = len(valid), added
	if added > 0 {
		s.audit(ctx, p, "ROOM", "catalog", nil, "CREATED", strconv.Itoa(added)+" habitaciones agregadas al catálogo")
	}
	return res, nil
}

func (s *kenfixService) UpdateRoom(ctx context.Context, p domain.Principal, number int, req domain.KenfixRoomPatch) (*domain.KenfixRoom, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	if req.Frequency != nil && (*req.Frequency < 1 || *req.Frequency > 3) {
		return nil, domain.FieldError("frequency", "la frecuencia tiene que ser 1, 2 o 3 revisiones por ciclo")
	}
	if req.Notes.Set && req.Notes.Value != nil {
		notes, err := domain.TrimOptional("notes", req.Notes.Value, 500)
		if err != nil {
			return nil, err
		}
		req.Notes.Value = notes
	}
	room, err := s.d.Kenfix.UpdateRoom(ctx, p.HotelID, number, req)
	if err != nil {
		return nil, err
	}
	var parts []string
	if req.Frequency != nil {
		parts = append(parts, "frecuencia "+strconv.Itoa(*req.Frequency)+"×")
	}
	if req.OutOfService != nil {
		parts = append(parts, map[bool]string{true: "fuera de servicio", false: "en servicio"}[*req.OutOfService])
	}
	if req.Notes.Set {
		parts = append(parts, "notas")
	}
	n := number
	s.audit(ctx, p, "ROOM", strconv.Itoa(number), &n, "UPDATED", strings.Join(parts, ", "))
	return room, nil
}

func (s *kenfixService) SetFrequencies(ctx context.Context, p domain.Principal, req domain.KenfixFrequenciesRequest) (*domain.KenfixBulkResult, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	if len(req.Three)+len(req.Two) > kenfixMaxBulk {
		return nil, domain.Validation("demasiadas habitaciones")
	}
	rooms, err := s.d.Kenfix.Rooms(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	have := roomsByNumber(rooms)
	res := &domain.KenfixBulkResult{Ignored: []int{}}
	byNumber := map[int]int{}
	for _, l := range []struct {
		list []int
		freq int
	}{{req.Three, 3}, {req.Two, 2}} {
		for _, n := range l.list {
			if _, ok := have[n]; !ok {
				res.Ignored = append(res.Ignored, n)
				continue
			}
			if f, ok := byNumber[n]; ok && f != l.freq {
				return nil, domain.FieldError("two", "la habitación "+strconv.Itoa(n)+" está en las dos listas")
			}
			byNumber[n] = l.freq
		}
	}
	if err := s.d.Kenfix.SetFrequencies(ctx, p.HotelID, byNumber); err != nil {
		return nil, err
	}
	res.Applied = len(byNumber)
	s.audit(ctx, p, "ROOM", "frequencies", nil, "UPDATED", strconv.Itoa(len(req.Three))+" con 3×, "+strconv.Itoa(len(req.Two))+" con 2×")
	return res, nil
}

func (s *kenfixService) SetUsage(ctx context.Context, p domain.Principal, req domain.KenfixUsageRequest) (*domain.KenfixBulkResult, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 || len(req.Items) > kenfixMaxBulk {
		return nil, domain.FieldError("items", "mandá entre 1 y 2000 habitaciones")
	}
	rooms, err := s.d.Kenfix.Rooms(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	have := roomsByNumber(rooms)
	res := &domain.KenfixBulkResult{Ignored: []int{}}
	byNumber := map[int]int{}
	for _, it := range req.Items {
		if it.Nights < 0 || it.Nights > 366 {
			return nil, domain.FieldError("items", "las noches de uso de la "+strconv.Itoa(it.Room)+" tienen que estar entre 0 y 366")
		}
		if _, ok := have[it.Room]; !ok {
			res.Ignored = append(res.Ignored, it.Room)
			continue
		}
		byNumber[it.Room] = it.Nights
	}
	if err := s.d.Kenfix.SetUsage(ctx, p.HotelID, byNumber); err != nil {
		return nil, err
	}
	res.Applied = len(byNumber)
	s.audit(ctx, p, "ROOM", "usage", nil, "UPDATED", "Uso del año de "+strconv.Itoa(len(byNumber))+" habitaciones")
	return res, nil
}

// ── Revisiones ──────────────────────────────────────────────────────────────

// roomReviews devuelve las revisiones de una habitación con los datos
// calculados y las fotos, de la más nueva a la más vieja.
func (s *kenfixService) roomReviews(ctx context.Context, hotelID string, room domain.KenfixRoom, today domain.Date) ([]domain.KenfixReview, error) {
	settings, err := s.d.Kenfix.Settings(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	list, err := s.d.Kenfix.Reviews(ctx, hotelID, room.ID)
	if err != nil {
		return nil, err
	}
	c := domain.ComputeKenfixPlan(today, settings, []domain.KenfixRoom{room}, facts(list), nil)
	applyFlags(list, c)
	s.withReviewPhotos(ctx, hotelID, list)
	return list, nil
}

func (s *kenfixService) findRoom(ctx context.Context, hotelID string, number int) (*domain.KenfixRoom, error) {
	rooms, err := s.d.Kenfix.Rooms(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	if r, ok := roomsByNumber(rooms)[number]; ok {
		return &r, nil
	}
	return nil, domain.NotFound("la habitación " + strconv.Itoa(number) + " no está en el catálogo de Ken-Fix")
}

func (s *kenfixService) roomByID(ctx context.Context, hotelID, id string) (*domain.KenfixRoom, error) {
	rooms, err := s.d.Kenfix.Rooms(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	for _, r := range rooms {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, domain.NotFound("habitación no encontrada")
}

func (s *kenfixService) RoomReviews(ctx context.Context, p domain.Principal, number int) ([]domain.KenfixReview, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	room, err := s.findRoom(ctx, p.HotelID, number)
	if err != nil {
		return nil, err
	}
	_, _, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	return s.roomReviews(ctx, p.HotelID, *room, today)
}

func (s *kenfixService) Reviews(ctx context.Context, p domain.Principal, from, to string, q domain.PageQuery) (domain.Page[domain.KenfixReview], error) {
	empty := domain.Page[domain.KenfixReview]{Items: []domain.KenfixReview{}}
	if err := requireStaff(p); err != nil {
		return empty, err
	}
	st, err := s.load(ctx, p.HotelID)
	if err != nil {
		return empty, err
	}
	f, t := st.today.AddDays(-365), st.today
	if from != "" {
		if f, err = domain.ParseDate("from", from); err != nil {
			return empty, err
		}
	}
	if to != "" {
		if t, err = domain.ParseDate("to", to); err != nil {
			return empty, err
		}
	}
	if t < f || f < t.AddDays(-2*366) {
		return empty, domain.FieldError("from", "el período tiene que ser de hasta dos años")
	}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return empty, err
	}
	limit := q.LimitOr(500, 2000)
	numbers := map[string]int{}
	for _, r := range st.rooms {
		numbers[r.ID] = r.Number
	}
	// el repo ya las devuelve de la más nueva a la más vieja; se reordena por (fecha, id) para el cursor
	list := st.reviews
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Date != list[j].Date {
			return list[i].Date > list[j].Date
		}
		return list[i].ID > list[j].ID
	})
	for _, r := range list {
		if r.Date < f || r.Date > t {
			continue
		}
		if cur != nil && (string(r.Date) > cur.Key || (string(r.Date) == cur.Key && r.ID >= cur.ID)) {
			continue
		}
		if len(empty.Items) == limit {
			last := empty.Items[limit-1]
			empty.NextCursor = domain.Cursor{Key: string(last.Date), ID: last.ID}.Encode()
			break
		}
		r.Photos = []domain.Attachment{}
		empty.Items = append(empty.Items, r)
	}
	return empty, nil
}

func reviewSummary(r domain.KenfixReviewFields) string {
	out := string(r.Status) + " · " + string(r.Date)
	if r.BlockPriority != nil {
		out += " · prioridad " + string(*r.BlockPriority)
	}
	if r.BlockDate != nil {
		out += " · bloqueo " + string(*r.BlockDate)
	}
	if probs := domain.ProblemItems(r.Checklist); len(probs) > 0 {
		out += " · con problema: " + strings.Join(probs, ", ")
	}
	return out
}

func (s *kenfixService) CreateReview(ctx context.Context, p domain.Principal, req domain.KenfixReviewRequest) (*domain.KenfixReview, bool, error) {
	if err := requireStaff(p); err != nil {
		return nil, false, err
	}
	return s.createReview(ctx, p, req)
}

func (s *kenfixService) createReview(ctx context.Context, p domain.Principal, req domain.KenfixReviewRequest) (*domain.KenfixReview, bool, error) {
	id := uuid.NewString()
	if strings.TrimSpace(req.ID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(req.ID))
		if err != nil {
			return nil, false, domain.FieldError("id", "el id tiene que ser un UUID generado por el cliente")
		}
		id = parsed.String()
		if _, err := s.d.Kenfix.Review(ctx, p.HotelID, id); err == nil {
			r, err := s.reviewView(ctx, p.HotelID, id)
			return r, false, err
		} else if !domain.IsKind(err, domain.KindNotFound) {
			return nil, false, err
		}
	}
	_, now, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, false, err
	}
	room, err := s.findRoom(ctx, p.HotelID, req.Room)
	if domain.IsKind(err, domain.KindNotFound) {
		return nil, false, domain.FieldError("room", "la habitación "+strconv.Itoa(req.Room)+" no está en el catálogo de Ken-Fix")
	} else if err != nil {
		return nil, false, err
	}
	status, err := domain.ParseKenfixStatus(req.Status)
	if err != nil {
		return nil, false, err
	}
	date := today
	if strings.TrimSpace(req.Date) != "" {
		if date, err = domain.ParseDate("date", strings.TrimSpace(req.Date)); err != nil {
			return nil, false, err
		}
	}
	fields, err := domain.ValidateKenfixReview(today, domain.KenfixReviewFields{
		Date: date, Status: status, Details: req.Details, Checklist: req.Checklist,
	}, req.BlockPriority, req.BlockDate)
	if err != nil {
		return nil, false, err
	}
	row := domain.KenfixReviewRow{ID: id, HotelID: p.HotelID, RoomID: room.ID, Room: room.Number, KenfixReviewFields: fields,
		ActorID: p.UserID, At: now.UTC()}
	var change domain.KenfixBlockChange
	created, err := s.d.Kenfix.SaveReview(ctx, row, true, func(open *domain.KenfixBlock) (domain.KenfixBlockChange, error) {
		ch, err := domain.DecideKenfixBlock(row, nil, open, req.CloseOpenBlock)
		change = ch
		return ch, err
	})
	if err != nil {
		return nil, false, err
	}
	if created {
		n := room.Number
		s.audit(ctx, p, "REVIEW", id, &n, "CREATED", reviewSummary(fields))
		s.auditBlockChange(ctx, p, n, change)
	}
	r, err := s.reviewView(ctx, p.HotelID, id)
	return r, created, err
}

func (s *kenfixService) auditBlockChange(ctx context.Context, p domain.Principal, room int, ch domain.KenfixBlockChange) {
	switch ch.Action {
	case domain.BlockActionCreate:
		s.audit(ctx, p, "BLOCK", "", &room, "CREATED", "Bloqueo abierto, prioridad "+string(ch.Block.Priority))
	case domain.BlockActionUpdate:
		s.audit(ctx, p, "BLOCK", ch.BlockID, &room, "UPDATED", "Actualizado por una revisión")
	case domain.BlockActionDone:
		s.audit(ctx, p, "BLOCK", ch.BlockID, &room, "DONE", "Cerrado como hecho al guardar una revisión OK")
	case domain.BlockActionCancel:
		s.audit(ctx, p, "BLOCK", ch.BlockID, &room, "CANCELLED", "Anulado: se corrigió la revisión que lo abrió")
	}
}

// reviewView devuelve la revisión con los datos calculados y las fotos.
func (s *kenfixService) reviewView(ctx context.Context, hotelID, id string) (*domain.KenfixReview, error) {
	r, err := s.d.Kenfix.Review(ctx, hotelID, id)
	if err != nil {
		return nil, err
	}
	room, err := s.roomByID(ctx, hotelID, r.RoomID)
	if err != nil {
		return nil, err
	}
	_, _, today, err := s.clock(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	list, err := s.roomReviews(ctx, hotelID, *room, today)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == r.ID {
			return &list[i], nil
		}
	}
	return nil, domain.NotFound("revisión no encontrada")
}

func (s *kenfixService) UpdateReview(ctx context.Context, p domain.Principal, id string, req domain.KenfixReviewPatch) (*domain.KenfixReview, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	prev, err := s.d.Kenfix.Review(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	_, now, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	fields := domain.KenfixReviewFields{Date: prev.Date, Status: prev.Status, Details: prev.Details, Checklist: prev.Checklist}
	if req.Date != nil {
		if fields.Date, err = domain.ParseDate("date", strings.TrimSpace(*req.Date)); err != nil {
			return nil, err
		}
	}
	if req.Status != nil {
		if fields.Status, err = domain.ParseKenfixStatus(*req.Status); err != nil {
			return nil, err
		}
	}
	if req.Details != nil {
		fields.Details = *req.Details
	}
	if req.Checklist != nil {
		fields.Checklist = *req.Checklist
	}
	// Lo que no viene se conserva si el estado sigue pidiendo bloqueo; con OK se borra.
	var priority, blockDate *string
	if req.BlockPriority.Set {
		priority = req.BlockPriority.Value
	} else if fields.Status.OpensBlock() && prev.BlockPriority != nil {
		v := string(*prev.BlockPriority)
		priority = &v
	}
	if req.BlockDate.Set {
		blockDate = req.BlockDate.Value
	} else if fields.Status == domain.KenfixBlockPending && prev.BlockDate != nil {
		v := string(*prev.BlockDate)
		blockDate = &v
	}
	if fields, err = domain.ValidateKenfixReview(today, fields, priority, blockDate); err != nil {
		return nil, err
	}
	row := domain.KenfixReviewRow{ID: prev.ID, HotelID: p.HotelID, RoomID: prev.RoomID, Room: prev.Room, KenfixReviewFields: fields,
		ActorID: p.UserID, At: now.UTC()}
	var change domain.KenfixBlockChange
	if _, err := s.d.Kenfix.SaveReview(ctx, row, false, func(open *domain.KenfixBlock) (domain.KenfixBlockChange, error) {
		ch, err := domain.DecideKenfixBlock(row, prev, open, req.CloseOpenBlock)
		change = ch
		return ch, err
	}); err != nil {
		return nil, err
	}
	n := prev.Room
	s.audit(ctx, p, "REVIEW", id, &n, "UPDATED", reviewSummary(fields))
	s.auditBlockChange(ctx, p, n, change)
	return s.reviewView(ctx, p.HotelID, id)
}

func (s *kenfixService) DeleteReview(ctx context.Context, p domain.Principal, id string) error {
	if err := requireStaff(p); err != nil {
		return err
	}
	prev, err := s.d.Kenfix.Review(ctx, p.HotelID, id)
	if err != nil {
		return err
	}
	if err := s.d.Kenfix.DeleteReview(ctx, p.HotelID, id, p.UserID, s.d.Clock().UTC()); err != nil {
		return err
	}
	n := prev.Room
	s.audit(ctx, p, "REVIEW", id, &n, "DELETED", reviewSummary(prev.Fields()))
	return nil
}

func (s *kenfixService) AddReviewPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	if _, err := s.d.Kenfix.Review(ctx, p.HotelID, id); err != nil {
		return nil, err
	}
	return s.photos.save(ctx, p.HotelID, domain.OwnerKenfixReview, id, p.UserID, data)
}

// ── Bloqueos ────────────────────────────────────────────────────────────────

func (s *kenfixService) Blocks(ctx context.Context, p domain.Principal, status, since string) ([]domain.KenfixBlock, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	var list []domain.KenfixBlock
	var err error
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "", string(domain.BlockOpen):
		list, err = s.d.Kenfix.Blocks(ctx, p.HotelID, domain.BlockOpen, nil, kenfixMaxBulk)
	case string(domain.BlocksClosed):
		hotel, _, today, cerr := s.clock(ctx, p.HotelID)
		if cerr != nil {
			return nil, cerr
		}
		from := today.AddDays(-kenfixClosedDefault)
		if since != "" {
			if from, err = domain.ParseDate("since", since); err != nil {
				return nil, err
			}
			if from < today.AddDays(-2*366) {
				return nil, domain.FieldError("since", "se pueden pedir hasta dos años hacia atrás")
			}
		}
		t := from.Time()
		start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, hotel.Location())
		list, err = s.d.Kenfix.Blocks(ctx, p.HotelID, domain.BlocksClosed, &start, kenfixMaxClosedBlocks)
	default:
		return nil, domain.FieldError("status", "status tiene que ser OPEN o CLOSED")
	}
	if err != nil {
		return nil, err
	}
	s.withBlockPhotos(ctx, p.HotelID, list)
	return list, nil
}

func (s *kenfixService) blockView(ctx context.Context, hotelID, id string) (*domain.KenfixBlock, error) {
	b, err := s.d.Kenfix.Block(ctx, hotelID, id)
	if err != nil {
		return nil, err
	}
	list := []domain.KenfixBlock{*b}
	s.withBlockPhotos(ctx, hotelID, list)
	return &list[0], nil
}

func (s *kenfixService) UpdateBlock(ctx context.Context, p domain.Principal, id string, req domain.KenfixBlockPatch) (*domain.KenfixBlock, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	_, _, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	b, err := s.d.Kenfix.UpdateBlock(ctx, p.HotelID, id, func(cur domain.KenfixBlock) (domain.KenfixBlock, error) {
		return domain.ApplyKenfixBlockPatch(today, cur, req)
	})
	if err != nil {
		return nil, err
	}
	var parts []string
	if req.Priority != nil {
		parts = append(parts, "prioridad "+string(b.Priority))
	}
	if req.Details != nil {
		parts = append(parts, "detalle")
	}
	if req.BlockDate.Set {
		if b.BlockDate != nil {
			parts = append(parts, "fecha de bloqueo "+string(*b.BlockDate))
		} else {
			parts = append(parts, "sin fecha")
		}
	}
	if req.ReturnDate.Set {
		parts = append(parts, "fecha de devolución")
	}
	n := b.Room
	s.audit(ctx, p, "BLOCK", id, &n, "UPDATED", strings.Join(parts, ", "))
	return s.blockView(ctx, p.HotelID, id)
}

func (s *kenfixService) BlockOp(ctx context.Context, p domain.Principal, id, op string) (*domain.KenfixBlock, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	now := s.d.Clock().UTC()
	b, err := s.d.Kenfix.UpdateBlock(ctx, p.HotelID, id, func(cur domain.KenfixBlock) (domain.KenfixBlock, error) {
		return domain.ApplyKenfixBlockOp(cur, op, p.UserID, now)
	})
	if err != nil {
		return nil, err
	}
	action := map[string]string{domain.BlockOpDone: "DONE", domain.BlockOpCancel: "CANCELLED", domain.BlockOpReopen: "REOPENED"}[op]
	n := b.Room
	s.audit(ctx, p, "BLOCK", id, &n, action, "")
	return s.blockView(ctx, p.HotelID, id)
}

func (s *kenfixService) ApplyBlockDates(ctx context.Context, p domain.Principal, req domain.KenfixBlockDatesRequest) (*domain.KenfixBlockDatesResult, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 || len(req.Items) > kenfixMaxBulk {
		return nil, domain.FieldError("items", "mandá entre 1 y 2000 fechas")
	}
	_, _, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	// se valida todo antes de guardar nada
	type item struct {
		block, ret *domain.Date
	}
	byRoom := map[int]item{}
	var order []int
	for i, it := range req.Items {
		field := "items[" + strconv.Itoa(i) + "]"
		if !domain.ValidRoomNumber(it.Room) {
			return nil, domain.FieldError(field+".room", "número de habitación inválido")
		}
		d, err := domain.ParseKenfixBlockDate(today, field+".blockDate", it.BlockDate)
		if err != nil {
			return nil, err
		}
		var ret *domain.Date
		if it.ReturnDate != nil && strings.TrimSpace(*it.ReturnDate) != "" {
			r, err := domain.ParseKenfixBlockDate(today, field+".returnDate", *it.ReturnDate)
			if err != nil {
				return nil, err
			}
			if r < d {
				return nil, domain.FieldError(field+".returnDate", "la devolución no puede ser antes del bloqueo")
			}
			ret = &r
		}
		if _, ok := byRoom[it.Room]; !ok {
			order = append(order, it.Room)
		}
		byRoom[it.Room] = item{block: &d, ret: ret}
	}
	open, err := s.d.Kenfix.Blocks(ctx, p.HotelID, domain.BlockOpen, nil, kenfixMaxBulk)
	if err != nil {
		return nil, err
	}
	openByNumber := map[int]string{}
	for _, b := range open {
		openByNumber[b.Room] = b.ID
	}
	res := &domain.KenfixBlockDatesResult{Applied: []int{}, Ignored: []int{}}
	for _, room := range order {
		id, ok := openByNumber[room]
		if !ok {
			res.Ignored = append(res.Ignored, room)
			continue
		}
		it := byRoom[room]
		if _, err := s.d.Kenfix.UpdateBlock(ctx, p.HotelID, id, func(cur domain.KenfixBlock) (domain.KenfixBlock, error) {
			if cur.Status != domain.BlockOpen {
				return cur, domain.Conflict("NOT_OPEN", "el bloqueo ya estaba cerrado")
			}
			cur.BlockDate = it.block
			if it.ret != nil {
				cur.ReturnDate = it.ret
			}
			return cur, nil
		}); err != nil {
			if domain.IsKind(err, domain.KindConflict) || domain.IsKind(err, domain.KindNotFound) {
				res.Ignored = append(res.Ignored, room)
				continue
			}
			return nil, err
		}
		res.Applied = append(res.Applied, room)
		n := room
		s.audit(ctx, p, "BLOCK", id, &n, "UPDATED", "Fecha de bloqueo importada: "+string(*it.block))
	}
	return res, nil
}

func (s *kenfixService) MarkBlocksExported(ctx context.Context, p domain.Principal) (*domain.KenfixExportMark, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	at := s.d.Clock().UTC()
	prev, err := s.d.Kenfix.MarkBlockExport(ctx, p.HotelID, at)
	if err != nil {
		return nil, err
	}
	return &domain.KenfixExportMark{PreviousExportAt: prev, ExportedAt: at}, nil
}

// ── Lista de libres ─────────────────────────────────────────────────────────

func (s *kenfixService) TodayVacancy(ctx context.Context, p domain.Principal) (*domain.KenfixVacancyList, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	_, _, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	// la de ayer no se usa: solo se busca la de hoy
	return s.d.Kenfix.Vacancy(ctx, p.HotelID, today)
}

func (s *kenfixService) SaveTodayVacancy(ctx context.Context, p domain.Principal, req domain.KenfixVacancyRequest) (*domain.KenfixVacancyResult, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 || len(req.Items) > kenfixMaxBulk {
		return nil, domain.FieldError("items", "la lista tiene que tener entre 1 y 2000 habitaciones")
	}
	_, now, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	rooms, err := s.d.Kenfix.Rooms(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	have := roomsByNumber(rooms)
	res := &domain.KenfixVacancyResult{Ignored: []int{}}
	items := []domain.KenfixVacancyItem{}
	index := map[int]int{}
	for _, it := range req.Items {
		if _, ok := have[it.Room]; !ok {
			res.Ignored = append(res.Ignored, it.Room)
			continue
		}
		raw := truncate(strings.TrimSpace(it.RawStatus), 80)
		v := domain.KenfixVacancyItem{Room: it.Room, Arrival: it.Arrival || domain.HasArrivalWord(raw), RawStatus: raw}
		if i, ok := index[it.Room]; ok {
			v.Arrival = v.Arrival || items[i].Arrival
			items[i] = v
			continue
		}
		index[it.Room] = len(items)
		items = append(items, v)
	}
	if len(items) == 0 {
		return nil, domain.FieldError("items", "ninguna habitación de la lista está en el catálogo de Ken-Fix")
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Room < items[j].Room })
	l := domain.KenfixVacancyList{Date: today, LoadedAt: now.UTC(), LoadedByID: p.UserID, Items: items}
	if err := s.d.Kenfix.SaveVacancy(ctx, p.HotelID, l); err != nil {
		return nil, err
	}
	s.audit(ctx, p, "VACANCY", string(today), nil, "UPDATED", strconv.Itoa(len(items))+" libres")
	saved, err := s.d.Kenfix.Vacancy(ctx, p.HotelID, today)
	if err != nil {
		return nil, err
	}
	if saved != nil {
		res.List = *saved
	}
	return res, nil
}

// ── Log, importador y avisos ────────────────────────────────────────────────

func (s *kenfixService) Audit(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.KenfixAuditEntry], error) {
	if err := requireKenfixAdmin(p); err != nil {
		return domain.Page[domain.KenfixAuditEntry]{Items: []domain.KenfixAuditEntry{}}, err
	}
	return s.d.Kenfix.Audit(ctx, p.HotelID, q)
}

// importNamespace genera ids determinísticos para las revisiones viejas sin id:
// importar dos veces el mismo respaldo no duplica.
var importNamespace = uuid.MustParse("6f1c2a52-5f0e-4c0b-9a8e-6b2f3c1d7e90")

// importDate acepta "2026-06-12", "2026-06-12T10:00:00Z" o "12/06/2026".
func importDate(s string) (domain.Date, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if d, err := domain.ParseDate("date", s[:10]); err == nil {
			return d, true
		}
	}
	if t, err := time.Parse("02/01/2006", s); err == nil {
		return domain.DateOf(t), true
	}
	return "", false
}

func (s *kenfixService) Import(ctx context.Context, p domain.Principal, req domain.KenfixImportRequest, dryRun bool) (*domain.KenfixImportResult, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	if len(req.Rooms) > kenfixMaxBulk || len(req.Reviews) > 20000 || len(req.Usage) > kenfixMaxBulk {
		return nil, domain.Validation("el respaldo es demasiado grande")
	}
	_, _, today, err := s.clock(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	res := &domain.KenfixImportResult{DryRun: dryRun, Warnings: []string{}}
	warn := func(msg string) {
		if len(res.Warnings) < 200 {
			res.Warnings = append(res.Warnings, msg)
		}
	}
	existing, err := s.d.Kenfix.Rooms(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	have := roomsByNumber(existing)
	known := map[int]bool{}
	for n := range have {
		known[n] = true
	}

	// 1. Habitaciones
	var toAdd []int
	type roomUpdate struct {
		number int
		patch  domain.KenfixRoomPatch
	}
	var updates []roomUpdate
	for i, r := range req.Rooms {
		n, ok := domain.AnyRoomNumber(r.Number)
		if !ok {
			warn("habitación " + strconv.Itoa(i+1) + ": número inválido, se ignora")
			continue
		}
		if !known[n] {
			known[n] = true
			toAdd = append(toAdd, n)
		}
		var patch domain.KenfixRoomPatch
		if r.Frequency != nil {
			if *r.Frequency < 1 || *r.Frequency > 3 {
				warn("habitación " + strconv.Itoa(n) + ": frecuencia inválida, queda en 1×")
			} else {
				f := *r.Frequency
				patch.Frequency = &f
			}
		}
		if r.OutOfService != nil {
			v := *r.OutOfService
			patch.OutOfService = &v
		}
		if patch.Frequency != nil || patch.OutOfService != nil {
			updates = append(updates, roomUpdate{n, patch})
		}
	}
	res.RoomsAdded, res.RoomsUpdated = len(toAdd), len(updates)
	if len(existing)+len(toAdd) > domain.MaxKenfixRooms {
		return nil, domain.Validation("el catálogo no puede tener más de 2000 habitaciones")
	}

	// 2. Uso del año
	usage := map[int]int{}
	for k, v := range req.Usage {
		n, ok := domain.ParseRoomNumber(k)
		if !ok || !known[n] {
			warn("uso del año: la habitación " + k + " no está en el catálogo, se ignora")
			continue
		}
		if v < 0 || v > 366 {
			warn("uso del año de la " + k + ": noches inválidas, se ignora")
			continue
		}
		usage[n] = v
	}
	res.UsageApplied = len(usage)

	// 3. Revisiones (de la más vieja a la más nueva, para que los bloqueos queden como en el original)
	type rev struct {
		req  domain.KenfixReviewRequest
		date domain.Date
	}
	var revs []rev
	for i, r := range req.Reviews {
		label := "revisión " + strconv.Itoa(i+1)
		n, ok := domain.AnyRoomNumber(r.Room)
		if !ok || !known[n] {
			warn(label + ": habitación desconocida, se ignora")
			continue
		}
		d, ok := importDate(r.Date)
		if !ok || d > today {
			warn(label + " (" + strconv.Itoa(n) + "): fecha inválida o futura, se ignora")
			continue
		}
		st, err := domain.ParseKenfixStatus(r.Status)
		if strings.TrimSpace(r.Status) == "" {
			st, err = domain.KenfixOK, nil
		}
		if err != nil {
			warn(label + " (" + strconv.Itoa(n) + "): estado desconocido «" + truncate(r.Status, 30) + "», se ignora")
			continue
		}
		id := strings.TrimSpace(r.ID)
		if _, err := uuid.Parse(id); err != nil {
			id = uuid.NewSHA1(importNamespace, []byte(p.HotelID+"|"+strconv.Itoa(n)+"|"+string(d)+"|"+string(st)+"|"+r.Details)).String()
		}
		in := domain.KenfixReviewRequest{ID: id, Room: n, Date: string(d), Status: string(st), Details: r.Details, Checklist: r.Checklist}
		if st.OpensBlock() {
			in.BlockPriority = r.BlockPriority
			if st == domain.KenfixBlockPending && r.BlockDate != nil {
				if bd, ok := importDate(*r.BlockDate); ok {
					v := string(bd)
					in.BlockDate = &v
				}
			}
		}
		if _, err := domain.ValidateKenfixReview(today, domain.KenfixReviewFields{Date: d, Status: st, Details: r.Details, Checklist: r.Checklist},
			in.BlockPriority, in.BlockDate); err != nil {
			de, _ := domain.AsError(err)
			msg := "datos inválidos"
			if de != nil {
				msg = de.Message
			}
			warn(label + " (" + strconv.Itoa(n) + "): " + msg + ", se ignora")
			continue
		}
		revs = append(revs, rev{in, d})
	}
	sort.SliceStable(revs, func(i, j int) bool { return revs[i].date < revs[j].date })
	for _, r := range revs {
		if _, err := s.d.Kenfix.Review(ctx, p.HotelID, r.req.ID); err == nil {
			res.ReviewsExisting++
		} else if domain.IsKind(err, domain.KindNotFound) {
			res.ReviewsAdded++
		} else {
			return nil, err
		}
	}
	if dryRun {
		return res, nil
	}

	if len(toAdd) > 0 {
		if _, err := s.d.Kenfix.AddRooms(ctx, p.HotelID, toAdd); err != nil {
			return nil, err
		}
	}
	for _, u := range updates {
		if _, err := s.d.Kenfix.UpdateRoom(ctx, p.HotelID, u.number, u.patch); err != nil {
			return nil, err
		}
	}
	if len(usage) > 0 {
		if err := s.d.Kenfix.SetUsage(ctx, p.HotelID, usage); err != nil {
			return nil, err
		}
	}
	for _, r := range revs {
		if _, _, err := s.createReview(ctx, p, r.req); err != nil {
			if de, ok := domain.AsError(err); ok {
				warn("revisión de la " + strconv.Itoa(r.req.Room) + " del " + string(r.date) + ": " + de.Message)
				continue
			}
			return nil, err
		}
	}
	s.audit(ctx, p, "ROOM", "import", nil, "IMPORTED", strconv.Itoa(res.RoomsAdded)+" habitaciones, "+strconv.Itoa(res.ReviewsAdded)+" revisiones")
	return res, nil
}

// blocksOn: habitaciones con bloqueo abierto en esa fecha, ordenadas.
func blocksOn(blocks []domain.KenfixBlock, day domain.Date) []int {
	out := []int{}
	for _, b := range blocks {
		if b.Status == domain.BlockOpen && b.BlockDate != nil && *b.BlockDate == day {
			out = append(out, b.Room)
		}
	}
	sort.Ints(out)
	return out
}

func (s *kenfixService) notifyHotel(ctx context.Context, hotel domain.Hotel, force bool) (domain.KenfixNotifyResult, error) {
	res := domain.KenfixNotifyResult{HotelID: hotel.ID, Rooms: []int{}}
	now := s.d.Clock()
	local := now.In(hotel.Location())
	today := hotel.LocalDate(now)
	settings, err := s.d.Kenfix.Settings(ctx, hotel.ID)
	if err != nil {
		return res, err
	}
	open, err := s.d.Kenfix.Blocks(ctx, hotel.ID, domain.BlockOpen, nil, kenfixMaxBulk)
	if err != nil {
		return res, err
	}
	res.Rooms = blocksOn(open, today)
	if len(res.Rooms) == 0 {
		res.Reason = "no hay habitaciones que se bloqueen hoy"
		return res, nil
	}
	minutes := local.Hour()*60 + local.Minute()
	if !force && (minutes < kenfixPushFromMinutes || minutes >= domain.ClockMinutes(settings.BlockReleaseTime)) {
		res.Reason = "fuera del horario del aviso"
		return res, nil
	}
	claimed, err := s.d.Kenfix.ClaimDailyPush(ctx, hotel.ID, today)
	if err != nil {
		return res, err
	}
	if !claimed {
		res.Reason = "el aviso de hoy ya salió"
		return res, nil
	}
	if s.d.Notifier != nil {
		if err := s.d.Notifier.NotifyKenfixBlocksToday(ctx, hotel.ID, res.Rooms, settings.BlockReleaseTime); err != nil {
			return res, err
		}
	}
	res.Sent = true
	return res, nil
}

func (s *kenfixService) NotifyToday(ctx context.Context, p domain.Principal) (*domain.KenfixNotifyResult, error) {
	if err := requireKenfixAdmin(p); err != nil {
		return nil, err
	}
	hotel, err := s.d.Hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	res, err := s.notifyHotel(ctx, *hotel, true)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *kenfixService) RunDailyNotifications(ctx context.Context) ([]domain.KenfixNotifyResult, error) {
	out := []domain.KenfixNotifyResult{}
	q := domain.PageQuery{Limit: 200}
	for {
		page, err := s.d.Hotels.List(ctx, q)
		if err != nil {
			return out, err
		}
		for _, h := range page.Items {
			if !h.Active {
				continue
			}
			res, err := s.notifyHotel(ctx, h, false)
			if err != nil {
				slog.ErrorContext(ctx, "no se pudo mandar el aviso de Ken-Fix", "hotel_id", h.ID, "err", err)
				res.Reason = "error"
			}
			out = append(out, res)
		}
		if page.NextCursor == "" {
			return out, nil
		}
		q.Cursor = page.NextCursor
	}
}

// Home es el resumen para Inicio. nil si el hotel no tiene habitaciones cargadas.
func (s *kenfixService) Home(ctx context.Context, hotel domain.Hotel) (*domain.HomeKenfix, error) {
	st, err := s.load(ctx, hotel.ID)
	if err != nil {
		return nil, err
	}
	if len(st.rooms) == 0 {
		return nil, nil
	}
	local := st.now.In(hotel.Location())
	release := domain.ClockMinutes(st.settings.BlockReleaseTime)
	out := &domain.HomeKenfix{
		Rooms: len(st.rooms), BlocksToday: blocksOn(st.open, st.today), BlocksTomorrow: blocksOn(st.open, st.today.AddDays(1)),
		Released: release >= 0 && local.Hour()*60+local.Minute() >= release, ReleaseTime: st.settings.BlockReleaseTime,
		WeekDone: st.computed.Week.Done, WeekGoal: st.computed.Week.Goal, OpenBlocks: len(st.open),
	}
	for _, r := range st.computed.Rooms {
		if r.State == domain.RoomOverdue {
			out.Overdue++
		}
	}
	return out, nil
}
