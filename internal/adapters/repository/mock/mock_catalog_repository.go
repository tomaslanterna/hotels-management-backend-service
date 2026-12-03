package mock

import (
	"context"
	"sort"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type catalogRepository struct{ s *Store }

func NewCatalogRepository(s *Store) ports.CatalogRepository { return &catalogRepository{s: s} }

func catalogNotFound(kind domain.CatalogKind) error {
	if kind == domain.CatalogFailureType {
		return domain.NotFound("tipo de falla no encontrado")
	}
	return domain.NotFound("sector no encontrado")
}

func (r *catalogRepository) List(_ context.Context, kind domain.CatalogKind, hotelID string, includeInactive bool) ([]domain.CatalogItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.CatalogItem{}
	for _, c := range r.s.catalogs[kind] {
		if c.hotelID == hotelID && (c.Active || includeInactive) {
			out = append(out, c.CatalogItem)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out, nil
}

func (s *Store) catalogFind(kind domain.CatalogKind, hotelID string, match func(*catalogRow) bool) *catalogRow {
	for _, c := range s.catalogs[kind] {
		if c.hotelID == hotelID && match(c) {
			return c
		}
	}
	return nil
}

func (r *catalogRepository) GetByID(_ context.Context, kind domain.CatalogKind, hotelID, id string) (*domain.CatalogItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if c := r.s.catalogFind(kind, hotelID, func(c *catalogRow) bool { return c.ID == id }); c != nil {
		cp := c.CatalogItem
		return &cp, nil
	}
	return nil, catalogNotFound(kind)
}

func (r *catalogRepository) FindByName(_ context.Context, kind domain.CatalogKind, hotelID, name string) (*domain.CatalogItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if c := r.s.catalogFind(kind, hotelID, func(c *catalogRow) bool { return strings.EqualFold(c.Name, strings.TrimSpace(name)) }); c != nil {
		cp := c.CatalogItem
		return &cp, nil
	}
	return nil, catalogNotFound(kind)
}

func (r *catalogRepository) Create(_ context.Context, kind domain.CatalogKind, hotelID string, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if r.s.catalogFind(kind, hotelID, func(c *catalogRow) bool { return strings.EqualFold(c.Name, *req.Name) }) != nil {
		return nil, domain.Conflict("DUPLICATE", "ya existe un registro con ese nombre")
	}
	pos := len(r.s.catalogs[kind]) + 1
	if req.Position != nil {
		pos = *req.Position
	}
	c := &catalogRow{hotelID: hotelID, CatalogItem: domain.CatalogItem{ID: r.s.nextID("cat"), Name: *req.Name, Position: pos, Active: true}}
	r.s.catalogs[kind] = append(r.s.catalogs[kind], c)
	cp := c.CatalogItem
	return &cp, nil
}

func (r *catalogRepository) Update(_ context.Context, kind domain.CatalogKind, hotelID, id string, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c := r.s.catalogFind(kind, hotelID, func(c *catalogRow) bool { return c.ID == id })
	if c == nil {
		return nil, catalogNotFound(kind)
	}
	if req.Name != nil {
		if o := r.s.catalogFind(kind, hotelID, func(o *catalogRow) bool { return o.ID != id && strings.EqualFold(o.Name, *req.Name) }); o != nil {
			return nil, domain.Conflict("DUPLICATE", "ya existe un registro con ese nombre")
		}
		c.Name = *req.Name
	}
	if req.Position != nil {
		c.Position = *req.Position
	}
	if req.Active != nil {
		c.Active = *req.Active
	}
	cp := c.CatalogItem
	return &cp, nil
}
