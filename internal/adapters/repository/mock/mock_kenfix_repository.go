package mock

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type kenfixSettingsRow struct {
	domain.KenfixSettings
	lastPush domain.Date
}

type kenfixReviewRow struct {
	domain.KenfixReviewRow
	createdBy string
	createdAt time.Time
	updatedBy *string
	updatedAt *time.Time
}

type kenfixBlockRow struct {
	domain.KenfixBlock
	hotelID string
}

type kenfixAuditRow struct {
	domain.KenfixAuditEntry
	hotelID string
}

type kenfixData struct {
	settings map[string]*kenfixSettingsRow
	rooms    map[string]*domain.KenfixRoom // por id
	roomHot  map[string]string             // id de habitación → hotel
	reviews  map[string]*kenfixReviewRow
	blocks   map[string]*kenfixBlockRow
	vacancy  map[string]domain.KenfixVacancyList // hotel|fecha
	audit    []kenfixAuditRow
}

func init() {
	provisioners = append(provisioners, func(s *Store, hotelID string) {
		s.kenfixInit()
		s.kf.settings[hotelID] = &kenfixSettingsRow{KenfixSettings: domain.DefaultKenfixSettings()}
	})
}

func (s *Store) kenfixInit() {
	if s.kf.settings != nil {
		return
	}
	s.kf = kenfixData{
		settings: map[string]*kenfixSettingsRow{}, rooms: map[string]*domain.KenfixRoom{}, roomHot: map[string]string{},
		reviews: map[string]*kenfixReviewRow{}, blocks: map[string]*kenfixBlockRow{}, vacancy: map[string]domain.KenfixVacancyList{},
	}
}

type kenfixRepository struct{ s *Store }

func NewKenfixRepository(s *Store) ports.KenfixRepository {
	s.mu.Lock()
	s.kenfixInit()
	s.mu.Unlock()
	return &kenfixRepository{s: s}
}

func (r *kenfixRepository) userName(id string) string {
	if u, ok := r.s.users[id]; ok {
		return u.Name
	}
	return ""
}

func (r *kenfixRepository) settingsRow(hotelID string) *kenfixSettingsRow {
	row, ok := r.s.kf.settings[hotelID]
	if !ok {
		row = &kenfixSettingsRow{KenfixSettings: domain.DefaultKenfixSettings()}
		r.s.kf.settings[hotelID] = row
	}
	return row
}

func (r *kenfixRepository) Settings(_ context.Context, hotelID string) (domain.KenfixSettings, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := r.settingsRow(hotelID).KenfixSettings
	out.ChecklistItems = append([]string(nil), out.ChecklistItems...)
	return out, nil
}

func (r *kenfixRepository) SaveSettings(_ context.Context, hotelID string, s domain.KenfixSettings, _ string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row := r.settingsRow(hotelID)
	export := row.LastBlockExportAt
	row.KenfixSettings = s
	row.LastBlockExportAt, row.UpdatedAt = export, &at
	return nil
}

func (r *kenfixRepository) MarkBlockExport(_ context.Context, hotelID string, at time.Time) (*time.Time, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row := r.settingsRow(hotelID)
	prev := row.LastBlockExportAt
	row.LastBlockExportAt = &at
	return prev, nil
}

func (r *kenfixRepository) ClaimDailyPush(_ context.Context, hotelID string, day domain.Date) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row := r.settingsRow(hotelID)
	if row.lastPush != "" && row.lastPush >= day {
		return false, nil
	}
	row.lastPush = day
	return true, nil
}

// ── Habitaciones ────────────────────────────────────────────────────────────

func (r *kenfixRepository) roomsOf(hotelID string) []*domain.KenfixRoom {
	var out []*domain.KenfixRoom
	for id, k := range r.s.kf.rooms {
		if r.s.kf.roomHot[id] == hotelID {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

func (r *kenfixRepository) Rooms(_ context.Context, hotelID string) ([]domain.KenfixRoom, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.KenfixRoom{}
	for _, k := range r.roomsOf(hotelID) {
		out = append(out, *k)
	}
	return out, nil
}

func (r *kenfixRepository) AddRooms(_ context.Context, hotelID string, numbers []int) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	have := map[int]bool{}
	for _, k := range r.roomsOf(hotelID) {
		have[k.Number] = true
	}
	added := 0
	for _, n := range numbers {
		if have[n] {
			continue
		}
		have[n] = true
		id := uuid.NewString()
		r.s.kf.rooms[id] = &domain.KenfixRoom{ID: id, Number: n, Frequency: 1}
		r.s.kf.roomHot[id] = hotelID
		added++
	}
	return added, nil
}

func (r *kenfixRepository) UpdateRoom(_ context.Context, hotelID string, number int, p domain.KenfixRoomPatch) (*domain.KenfixRoom, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, k := range r.roomsOf(hotelID) {
		if k.Number != number {
			continue
		}
		if p.Frequency != nil {
			k.Frequency = *p.Frequency
		}
		if p.OutOfService != nil {
			k.OutOfService = *p.OutOfService
		}
		if p.Notes.Set {
			k.Notes = p.Notes.Value
		}
		out := *k
		return &out, nil
	}
	return nil, domain.NotFound("la habitación no está en el catálogo de Ken-Fix")
}

func (r *kenfixRepository) SetFrequencies(_ context.Context, hotelID string, byNumber map[int]int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, k := range r.roomsOf(hotelID) {
		if f, ok := byNumber[k.Number]; ok {
			k.Frequency = f
		} else {
			k.Frequency = 1
		}
	}
	return nil
}

func (r *kenfixRepository) SetUsage(_ context.Context, hotelID string, byNumber map[int]int) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, k := range r.roomsOf(hotelID) {
		if v, ok := byNumber[k.Number]; ok {
			n := v
			k.UsageNights = &n
		}
	}
	return nil
}

// ── Revisiones ──────────────────────────────────────────────────────────────

func (r *kenfixRepository) reviewView(row *kenfixReviewRow) domain.KenfixReview {
	v := domain.KenfixReview{
		ID: row.ID, RoomID: row.RoomID, Date: row.Date, Status: row.Status, BlockPriority: row.BlockPriority,
		BlockDate: row.BlockDate, Details: row.Details, Checklist: append([]domain.KenfixCheck{}, row.Checklist...),
		CreatedByID: row.createdBy, CreatedByName: r.userName(row.createdBy), CreatedAt: row.createdAt,
		UpdatedByID: row.updatedBy, UpdatedAt: row.updatedAt, Photos: []domain.Attachment{},
	}
	if k, ok := r.s.kf.rooms[row.RoomID]; ok {
		v.Room = k.Number
	}
	if row.updatedBy != nil {
		n := r.userName(*row.updatedBy)
		v.UpdatedByName = &n
	}
	var latest *kenfixBlockRow
	for _, b := range r.s.kf.blocks {
		if b.OriginReviewID != nil && *b.OriginReviewID == row.ID && (latest == nil || b.CreatedAt.After(latest.CreatedAt)) {
			latest = b
		}
	}
	if latest != nil {
		id := latest.ID
		v.BlockID = &id
	}
	return v
}

func (r *kenfixRepository) Reviews(_ context.Context, hotelID, roomID string) ([]domain.KenfixReview, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.KenfixReview{}
	for _, row := range r.s.kf.reviews {
		if row.HotelID != hotelID || (roomID != "" && row.RoomID != roomID) {
			continue
		}
		out = append(out, r.reviewView(row))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (r *kenfixRepository) Review(_ context.Context, hotelID, id string) (*domain.KenfixReview, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.kf.reviews[strings.ToLower(id)]
	if !ok || row.HotelID != hotelID {
		return nil, domain.NotFound("revisión no encontrada")
	}
	v := r.reviewView(row)
	return &v, nil
}

func (r *kenfixRepository) openBlock(hotelID, roomID string) *kenfixBlockRow {
	for _, b := range r.s.kf.blocks {
		if b.hotelID == hotelID && b.RoomID == roomID && b.Status == domain.BlockOpen {
			return b
		}
	}
	return nil
}

func (r *kenfixRepository) SaveReview(_ context.Context, row domain.KenfixReviewRow, create bool,
	decide func(open *domain.KenfixBlock) (domain.KenfixBlockChange, error)) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if r.s.kf.roomHot[row.RoomID] != row.HotelID {
		return false, domain.NotFound("la habitación no está en el catálogo de Ken-Fix")
	}
	existing, exists := r.s.kf.reviews[row.ID]
	if create && exists {
		if existing.HotelID != row.HotelID {
			return false, domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
		}
		return false, nil
	}
	if !create && (!exists || existing.HotelID != row.HotelID) {
		return false, domain.NotFound("revisión no encontrada")
	}
	var open *domain.KenfixBlock
	if b := r.openBlock(row.HotelID, row.RoomID); b != nil {
		cp := b.KenfixBlock
		open = &cp
	}
	ch, err := decide(open)
	if err != nil {
		return false, err
	}
	// se guarda todo junto (como la transacción de Postgres)
	if create {
		r.s.kf.reviews[row.ID] = &kenfixReviewRow{KenfixReviewRow: row, createdBy: row.ActorID, createdAt: row.At}
	} else {
		actor, at := row.ActorID, row.At
		existing.KenfixReviewFields = row.KenfixReviewFields
		existing.updatedBy, existing.updatedAt = &actor, &at
	}
	r.applyBlockChange(row, ch)
	return create, nil
}

func (r *kenfixRepository) applyBlockChange(row domain.KenfixReviewRow, ch domain.KenfixBlockChange) {
	switch ch.Action {
	case domain.BlockActionCreate:
		b := ch.Block
		b.ID, b.RoomID, b.Room, b.Status = uuid.NewString(), row.RoomID, row.Room, domain.BlockOpen
		b.CreatedAt, b.UpdatedAt = row.At, row.At
		r.s.kf.blocks[b.ID] = &kenfixBlockRow{KenfixBlock: b, hotelID: row.HotelID}
	case domain.BlockActionUpdate:
		if cur, ok := r.s.kf.blocks[ch.BlockID]; ok {
			b := ch.Block
			cur.OriginReviewID, cur.Immediate, cur.Priority, cur.Details = b.OriginReviewID, b.Immediate, b.Priority, b.Details
			cur.DetectedOn, cur.BlockDate, cur.UpdatedAt = b.DetectedOn, b.BlockDate, row.At
		}
	case domain.BlockActionDone, domain.BlockActionCancel:
		if cur, ok := r.s.kf.blocks[ch.BlockID]; ok && cur.Status == domain.BlockOpen {
			cur.Status = domain.BlockDone
			if ch.Action == domain.BlockActionCancel {
				cur.Status = domain.BlockCancelled
			}
			at, actor := row.At, row.ActorID
			cur.ClosedAt, cur.ClosedByID, cur.UpdatedAt = &at, &actor, row.At
		}
	}
}

func (r *kenfixRepository) DeleteReview(_ context.Context, hotelID, id, actorID string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.kf.reviews[strings.ToLower(id)]
	if !ok || row.HotelID != hotelID {
		return domain.NotFound("revisión no encontrada")
	}
	for _, b := range r.s.kf.blocks {
		if b.OriginReviewID != nil && *b.OriginReviewID == row.ID {
			if b.Status == domain.BlockOpen {
				t, a := at, actorID
				b.Status, b.ClosedAt, b.ClosedByID = domain.BlockCancelled, &t, &a
			}
			b.OriginReviewID = nil
		}
	}
	delete(r.s.kf.reviews, row.ID)
	return nil
}

// ── Bloqueos ────────────────────────────────────────────────────────────────

func (r *kenfixRepository) blockView(b *kenfixBlockRow) domain.KenfixBlock {
	v := b.KenfixBlock
	if k, ok := r.s.kf.rooms[v.RoomID]; ok {
		v.Room = k.Number
	}
	v.ProblemItems, v.Photos = []string{}, []domain.Attachment{}
	if v.OriginReviewID != nil {
		if rev, ok := r.s.kf.reviews[*v.OriginReviewID]; ok {
			v.ProblemItems = domain.ProblemItems(rev.Checklist)
		}
	}
	if v.ClosedByID != nil {
		n := r.userName(*v.ClosedByID)
		v.ClosedByName = &n
	}
	return v
}

var priorityRank = map[domain.Priority]int{domain.PriorityHigh: 0, domain.PriorityMedium: 1, domain.PriorityLow: 2}

func (r *kenfixRepository) Blocks(_ context.Context, hotelID string, status domain.KenfixBlockStatus, closedSince *time.Time, limit int) ([]domain.KenfixBlock, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.KenfixBlock{}
	for _, b := range r.s.kf.blocks {
		if b.hotelID != hotelID {
			continue
		}
		if status == domain.BlockOpen && b.Status != domain.BlockOpen {
			continue
		}
		if status != domain.BlockOpen && (b.Status == domain.BlockOpen || (closedSince != nil && b.ClosedAt.Before(*closedSince))) {
			continue
		}
		out = append(out, r.blockView(b))
	}
	sort.Slice(out, func(i, j int) bool {
		a, c := out[i], out[j]
		if status == domain.BlockOpen {
			if priorityRank[a.Priority] != priorityRank[c.Priority] {
				return priorityRank[a.Priority] < priorityRank[c.Priority]
			}
			if a.DetectedOn != c.DetectedOn {
				return a.DetectedOn < c.DetectedOn
			}
			return a.Room < c.Room
		}
		return a.ClosedAt.After(*c.ClosedAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *kenfixRepository) Block(_ context.Context, hotelID, id string) (*domain.KenfixBlock, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	b, ok := r.s.kf.blocks[strings.ToLower(id)]
	if !ok || b.hotelID != hotelID {
		return nil, domain.NotFound("bloqueo no encontrado")
	}
	v := r.blockView(b)
	return &v, nil
}

func (r *kenfixRepository) UpdateBlock(ctx context.Context, hotelID, id string, change func(cur domain.KenfixBlock) (domain.KenfixBlock, error)) (*domain.KenfixBlock, error) {
	r.s.mu.Lock()
	b, ok := r.s.kf.blocks[strings.ToLower(id)]
	if !ok || b.hotelID != hotelID {
		r.s.mu.Unlock()
		return nil, domain.NotFound("bloqueo no encontrado")
	}
	next, err := change(r.blockView(b))
	if err != nil {
		r.s.mu.Unlock()
		return nil, err
	}
	if next.Status == domain.BlockOpen && b.Status != domain.BlockOpen {
		if o := r.openBlock(hotelID, b.RoomID); o != nil {
			r.s.mu.Unlock()
			return nil, domain.Conflict("DUPLICATE", "la habitación ya tiene un bloqueo abierto")
		}
	}
	b.Immediate, b.Priority, b.Details, b.BlockDate, b.ReturnDate = next.Immediate, next.Priority, next.Details, next.BlockDate, next.ReturnDate
	b.Status, b.ClosedAt, b.ClosedByID, b.UpdatedAt = next.Status, next.ClosedAt, next.ClosedByID, r.s.now()
	r.s.mu.Unlock()
	return r.Block(ctx, hotelID, id)
}

// ── Lista de libres ─────────────────────────────────────────────────────────

func (r *kenfixRepository) Vacancy(_ context.Context, hotelID string, day domain.Date) (*domain.KenfixVacancyList, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	l, ok := r.s.kf.vacancy[hotelID+"|"+string(day)]
	if !ok {
		return nil, nil
	}
	l.LoadedByName = r.userName(l.LoadedByID)
	l.Items = append([]domain.KenfixVacancyItem{}, l.Items...)
	return &l, nil
}

func (r *kenfixRepository) SaveVacancy(_ context.Context, hotelID string, l domain.KenfixVacancyList) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.kf.vacancy[hotelID+"|"+string(l.Date)] = l
	return nil
}

// ── Log ─────────────────────────────────────────────────────────────────────

func (r *kenfixRepository) AddAudit(_ context.Context, a domain.NewKenfixAudit) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.kf.audit = append(r.s.kf.audit, kenfixAuditRow{hotelID: a.HotelID, KenfixAuditEntry: domain.KenfixAuditEntry{
		ID: uuid.NewString(), Entity: a.Entity, EntityID: a.EntityID, Room: a.Room, Action: a.Action, Summary: a.Summary,
		ActorID: a.ActorID, At: a.At,
	}})
	return nil
}

func (r *kenfixRepository) Audit(_ context.Context, hotelID string, q domain.PageQuery) (domain.Page[domain.KenfixAuditEntry], error) {
	page := domain.Page[domain.KenfixAuditEntry]{Items: []domain.KenfixAuditEntry{}}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return page, err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var list []domain.KenfixAuditEntry
	for _, a := range r.s.kf.audit {
		if a.hotelID == hotelID {
			e := a.KenfixAuditEntry
			e.ActorName = r.userName(e.ActorID)
			list = append(list, e)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if !list[i].At.Equal(list[j].At) {
			return list[i].At.After(list[j].At)
		}
		return list[i].ID > list[j].ID
	})
	limit := q.LimitOr(50, 200)
	for _, e := range list {
		if cur != nil {
			t, err := cur.Time()
			if err != nil {
				return page, err
			}
			if e.At.After(t) || (e.At.Equal(t) && e.ID >= cur.ID) {
				continue
			}
		}
		if len(page.Items) == limit {
			last := page.Items[limit-1]
			page.NextCursor = domain.TimeCursor(last.At, last.ID)
			break
		}
		page.Items = append(page.Items, e)
	}
	return page, nil
}
