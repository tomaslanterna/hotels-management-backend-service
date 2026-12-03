package services

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// catalogService: sectores y tipos de falla del hotel (lectura: todos; escritura: ADMIN).
type catalogService struct {
	catalogs ports.CatalogRepository
}

func NewCatalogService(catalogs ports.CatalogRepository) ports.CatalogService {
	return &catalogService{catalogs: catalogs}
}

// Filters arma la respuesta de GET /v1/filters igual que antes, pero con los
// catálogos del hotel del usuario.
func (s *catalogService) Filters(ctx context.Context, p domain.Principal) (*domain.FiltersResponse, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	sectors, err := s.catalogs.List(ctx, domain.CatalogSector, p.HotelID, false)
	if err != nil {
		return nil, err
	}
	failures, err := s.catalogs.List(ctx, domain.CatalogFailureType, p.HotelID, false)
	if err != nil {
		return nil, err
	}
	resp := &domain.FiltersResponse{
		StatusOptions:      append([]domain.Option{}, domain.OrderStatuses...),
		PriorityOptions:    append([]domain.Option{}, domain.OrderPriorities...),
		LocationOptions:    make([]domain.Option, 0, len(sectors)),
		FailureTypeOptions: make([]domain.Option, 0, len(failures)),
	}
	for _, c := range sectors {
		resp.LocationOptions = append(resp.LocationOptions, domain.Option{Value: c.Name, Label: c.Name, ID: c.ID})
	}
	for _, c := range failures {
		resp.FailureTypeOptions = append(resp.FailureTypeOptions, domain.Option{Value: c.Name, Label: c.Name, ID: c.ID})
	}
	return resp, nil
}

func (s *catalogService) List(ctx context.Context, p domain.Principal, kind domain.CatalogKind, includeInactive bool) ([]domain.CatalogItem, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	return s.catalogs.List(ctx, kind, p.HotelID, includeInactive && p.Has(domain.RoleAdmin))
}

func (s *catalogService) Create(ctx context.Context, p domain.Principal, kind domain.CatalogKind, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	if err := req.Validate(true); err != nil {
		return nil, err
	}
	return s.catalogs.Create(ctx, kind, p.HotelID, req)
}

func (s *catalogService) Update(ctx context.Context, p domain.Principal, kind domain.CatalogKind, id string, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	if err := req.Validate(false); err != nil {
		return nil, err
	}
	return s.catalogs.Update(ctx, kind, p.HotelID, id, req)
}
