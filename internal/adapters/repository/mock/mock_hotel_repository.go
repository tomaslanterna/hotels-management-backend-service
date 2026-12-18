package mock

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type hotelRepository struct{ s *Store }

func NewHotelRepository(s *Store) ports.HotelRepository { return &hotelRepository{s: s} }

func (r *hotelRepository) List(_ context.Context, q domain.PageQuery) (domain.Page[domain.Hotel], error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	items := []domain.Hotel{}
	for _, h := range r.s.hotels {
		items = append(items, *h)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if l := q.LimitOr(100, 500); len(items) > l {
		items = items[:l]
	}
	return domain.Page[domain.Hotel]{Items: items}, nil
}

func (r *hotelRepository) GetByID(_ context.Context, id string) (*domain.Hotel, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if h, ok := r.s.hotels[id]; ok {
		cp := *h
		return &cp, nil
	}
	return nil, domain.NotFound("hotel no encontrado")
}

func (r *hotelRepository) Create(_ context.Context, req domain.CreateHotelRequest) (*domain.Hotel, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, h := range r.s.hotels {
		if h.Slug == req.Slug {
			return nil, domain.Conflict("DUPLICATE", "ya existe un hotel con ese slug")
		}
	}
	h := &domain.Hotel{ID: uuid.NewString(), Name: req.Name, Slug: req.Slug, City: req.City, TotalRooms: req.TotalRooms,
		Kitchens: req.KitchenCount(), Timezone: req.Timezone, Active: true, CreatedAt: r.s.now()}
	r.s.hotels[h.ID] = h
	r.s.provision(h.ID)
	cp := *h
	return &cp, nil
}

func (r *hotelRepository) Update(_ context.Context, id string, req domain.UpdateHotelRequest) (*domain.Hotel, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	h, ok := r.s.hotels[id]
	if !ok {
		return nil, domain.NotFound("hotel no encontrado")
	}
	if req.Name != nil {
		h.Name = strings.TrimSpace(*req.Name)
	}
	if req.City != nil {
		h.City = req.City
	}
	if req.TotalRooms != nil {
		h.TotalRooms = *req.TotalRooms
	}
	if req.Kitchens != nil {
		h.Kitchens = *req.Kitchens
	}
	if req.Timezone != nil {
		h.Timezone = *req.Timezone
	}
	if req.Active != nil {
		h.Active = *req.Active
	}
	cp := *h
	return &cp, nil
}
