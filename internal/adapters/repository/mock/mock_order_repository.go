package mock

import (
	"context"
	"sort"
	"strings"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// Órdenes de prueba.
const (
	OrderA1 = "ord-a1" // hotel A, #2588, PENDING, de usr-app-a
	OrderA2 = "ord-a2" // hotel A, #2589, IN_PROGRESS, asignada a usr-tech-a
	OrderB1 = "ord-b1" // hotel B, #100, PENDING, de usr-app-b
)

type orderRow struct {
	domain.Order
	hotelID string
}

type eventRow struct {
	hotelID string
	domain.OrderEvent
}

func init() {
	seeders = append(seeders, func(s *Store) {
		base := time.Date(2026, 7, 28, 10, 30, 0, 0, time.UTC)
		add := func(id, hotel string, number int, status domain.OrderStatus, applicant, applicantName string, assigned *string, sector string, created time.Time) {
			sec := s.catalogFind(domain.CatalogSector, hotel, func(c *catalogRow) bool { return c.Name == sector })
			o := domain.Order{ID: id, Number: number, CreatedAt: created, Status: status, Priority: domain.PriorityHigh,
				SectorID: &sec.ID, Sector: sec.Name, Location: sec.Name, Description: "Descripción " + id,
				ApplicantID: ptr(applicant), ApplicantName: applicantName, Photos: []domain.Attachment{}}
			if assigned != nil {
				o.AssignedToID = assigned
				o.OperatorName = ptr(s.users[*assigned].Name)
			}
			s.orders[id] = &orderRow{Order: o, hotelID: hotel}
			if number > s.counters[hotel] {
				s.counters[hotel] = number
			}
		}
		add(OrderA1, HotelA, 2588, domain.StatusPending, UserAppA, "Ana López (Gobernanta)", nil, "Habitación", base)
		add(OrderA2, HotelA, 2589, domain.StatusInProgress, UserAppA, "Ana López", ptr(UserTechA), "Piscina", base.Add(4*time.Hour))
		add(OrderB1, HotelB, 100, domain.StatusPending, UserAppB, "Pedro Ruiz", nil, "Cocina", base.Add(time.Hour))
	})
}

type orderRepository struct{ s *Store }

func NewOrderRepository(s *Store) ports.OrderRepository { return &orderRepository{s: s} }

var errOrderNotFound = domain.NotFound("orden no encontrada")

func (r *orderRepository) List(_ context.Context, hotelID string, f domain.OrderFilter, q domain.PageQuery) (domain.Page[domain.Order], error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.Order]{}, err
	}
	var items []domain.Order
	for _, o := range r.s.orders {
		if o.hotelID != hotelID || !matchOrder(o.Order, f) {
			continue
		}
		if cur != nil {
			t, err := cur.Time()
			if err != nil {
				return domain.Page[domain.Order]{}, err
			}
			if o.CreatedAt.After(t) || (o.CreatedAt.Equal(t) && o.ID >= cur.ID) {
				continue
			}
		}
		items = append(items, o.Order)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID > items[j].ID
	})
	limit := q.LimitOr(100, 5000)
	page := domain.Page[domain.Order]{Items: []domain.Order{}}
	if len(items) > limit {
		items = items[:limit]
		page.NextCursor = domain.TimeCursor(items[limit-1].CreatedAt, items[limit-1].ID)
	}
	page.Items = append(page.Items, items...)
	return page, nil
}

func matchOrder(o domain.Order, f domain.OrderFilter) bool {
	eq := func(filter, v string) bool {
		return filter == "" || strings.EqualFold(filter, "ALL") || strings.EqualFold(filter, v)
	}
	if !eq(f.Status, string(o.Status)) || !eq(f.FailureType, o.FailureType) {
		return false
	}
	if f.Priority != "" && !strings.EqualFold(f.Priority, "ALL") {
		if pr, _ := domain.ParsePriority(f.Priority); pr != o.Priority {
			return false
		}
	}
	if f.Location != "" && !strings.EqualFold(f.Location, "ALL") &&
		!strings.EqualFold(o.Sector, f.Location) && !strings.Contains(strings.ToLower(o.Location), strings.ToLower(f.Location)) {
		return false
	}
	if f.SectorID != "" && (o.SectorID == nil || *o.SectorID != f.SectorID) {
		return false
	}
	if f.FailureTypeID != "" && (o.FailureTypeID == nil || *o.FailureTypeID != f.FailureTypeID) {
		return false
	}
	if f.AssignedTo != "" && (o.AssignedToID == nil || *o.AssignedToID != f.AssignedTo) {
		return false
	}
	if f.ApplicantID != "" && (o.ApplicantID == nil || *o.ApplicantID != f.ApplicantID) {
		return false
	}
	if f.From != nil && o.CreatedAt.Before(*f.From) {
		return false
	}
	if f.To != nil && !o.CreatedAt.Before(*f.To) {
		return false
	}
	return true
}

func (r *orderRepository) Get(_ context.Context, hotelID, id string) (*domain.Order, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if o, ok := r.s.orders[id]; ok && o.hotelID == hotelID {
		cp := o.Order
		return &cp, nil
	}
	return nil, errOrderNotFound
}

func (r *orderRepository) Create(_ context.Context, n domain.NewOrder) (*domain.Order, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.counters[n.HotelID]++
	o := domain.Order{
		ID: n.ID, Number: r.s.counters[n.HotelID], CreatedAt: n.CreatedAt, UpdatedAt: &n.CreatedAt, Status: n.Status, Priority: n.Priority,
		SectorID: n.SectorID, PlaceDetail: n.PlaceDetail, Location: n.Location, FailureTypeID: n.FailureTypeID, FailureType: n.FailureType,
		Description: n.Description, Observations: n.Observations, ApplicantID: n.ApplicantID, ApplicantName: n.ApplicantName,
		AssignedToID: n.AssignedToID, OperatorName: n.OperatorName, PhotoBase64: n.PhotoBase64, RoomOutOfService: n.RoomOutOfService,
	}
	if n.Status == domain.StatusResolved {
		o.ResolvedAt = &n.CreatedAt
	}
	o.Sector = r.s.sectorName(n.HotelID, n.SectorID, n.Location)
	r.s.orders[o.ID] = &orderRow{Order: o, hotelID: n.HotelID}
	to := n.Status
	r.s.addEvents(n.HotelID, o.ID, []domain.NewOrderEvent{{Kind: domain.EventCreated, ToStatus: &to, AssignedToID: n.AssignedToID,
		ActorID: n.ActorID, ActorName: n.ActorName, CreatedAt: n.CreatedAt}})
	return &o, nil
}

func (s *Store) sectorName(hotelID string, sectorID *string, location string) string {
	if sectorID != nil {
		if c := s.catalogFind(domain.CatalogSector, hotelID, func(c *catalogRow) bool { return c.ID == *sectorID }); c != nil {
			return c.Name
		}
	}
	name, _ := domain.ParseLocation(location)
	return name
}

func (s *Store) addEvents(hotelID, orderID string, events []domain.NewOrderEvent) {
	for _, e := range events {
		s.seq++
		ev := domain.OrderEvent{ID: "ev-" + itoa(s.seq), OrderID: orderID, Kind: e.Kind, FromStatus: e.FromStatus, ToStatus: e.ToStatus,
			AssignedToID: e.AssignedToID, ActorName: e.ActorName, Comment: e.Comment, CreatedAt: e.CreatedAt}
		if e.ActorID != "" {
			ev.ActorID = ptr(e.ActorID)
		}
		if e.AssignedToID != nil {
			if u, ok := s.users[*e.AssignedToID]; ok {
				ev.AssignedToName = ptr(u.Name)
			}
		}
		s.events = append(s.events, eventRow{hotelID: hotelID, OrderEvent: ev})
	}
}

func (r *orderRepository) Update(_ context.Context, hotelID, id string, change func(domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error)) (*domain.Order, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.orders[id]
	if !ok || row.hotelID != hotelID {
		return nil, errOrderNotFound
	}
	patch, events, err := change(row.Order)
	if err != nil {
		return nil, err
	}
	if patch == nil {
		cp := row.Order
		return &cp, nil
	}
	o := &row.Order
	o.UpdatedAt = &patch.UpdatedAt
	if patch.Status != nil {
		o.Status = *patch.Status
	}
	if patch.Priority != nil {
		o.Priority = *patch.Priority
	}
	if patch.Location != nil {
		o.Location, o.SectorID, o.PlaceDetail = *patch.Location, patch.SectorID, patch.PlaceDetail
		o.Sector = r.s.sectorName(hotelID, patch.SectorID, *patch.Location)
	}
	if patch.FailureType != nil {
		o.FailureType, o.FailureTypeID = *patch.FailureType, patch.FailureTypeID
	}
	if patch.Description != nil {
		o.Description = *patch.Description
	}
	if patch.Observations != nil {
		o.Observations = *patch.Observations
	}
	if patch.ApplicantName != nil {
		o.ApplicantName = *patch.ApplicantName
	}
	if patch.ClearAssignment {
		o.AssignedToID, o.OperatorName = nil, nil
	} else if patch.AssignedToID != nil {
		o.AssignedToID, o.OperatorName = patch.AssignedToID, patch.OperatorName
	}
	if patch.ClearResolvedAt {
		o.ResolvedAt = nil
	} else if patch.ResolvedAt != nil {
		o.ResolvedAt = patch.ResolvedAt
	}
	if patch.RoomOutOfService != nil {
		o.RoomOutOfService = *patch.RoomOutOfService
	}
	if patch.PhotoBase64 != nil {
		o.PhotoBase64 = patch.PhotoBase64
	}
	r.s.addEvents(hotelID, id, events)
	cp := *o
	return &cp, nil
}

func (r *orderRepository) ListEvents(_ context.Context, hotelID, orderID string) ([]domain.OrderEvent, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.OrderEvent{}
	for i := len(r.s.events) - 1; i >= 0; i-- {
		if e := r.s.events[i]; e.hotelID == hotelID && e.OrderID == orderID {
			out = append(out, e.OrderEvent)
		}
	}
	return out, nil
}

func (r *orderRepository) Counts(_ context.Context, hotelID, userID, applicantID string, dayStart, dayEnd time.Time) (domain.OrderCounts, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var c domain.OrderCounts
	for _, o := range r.s.orders {
		if o.hotelID != hotelID || (applicantID != "" && (o.ApplicantID == nil || *o.ApplicantID != applicantID)) {
			continue
		}
		switch o.Status {
		case domain.StatusPending:
			c.Pending++
		case domain.StatusInProgress:
			c.InProgress++
		case domain.StatusResolved:
			if o.ResolvedAt != nil && !o.ResolvedAt.Before(dayStart) && o.ResolvedAt.Before(dayEnd) {
				c.ResolvedToday++
			}
		}
		if o.Status.Open() {
			if o.AssignedToID != nil && *o.AssignedToID == userID {
				c.AssignedToMe++
			}
			if o.Priority == domain.PriorityHigh {
				c.HighPriority++
			}
		}
	}
	return c, nil
}
