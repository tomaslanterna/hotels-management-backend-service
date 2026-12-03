package services

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// hotelService: alta y edición de hoteles (solo SUPERADMIN).
type hotelService struct {
	hotels ports.HotelRepository
}

func NewHotelService(hotels ports.HotelRepository) ports.HotelService {
	return &hotelService{hotels: hotels}
}

func (s *hotelService) List(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.Hotel], error) {
	if err := p.Require(domain.RoleSuperAdmin); err != nil {
		return domain.Page[domain.Hotel]{}, err
	}
	return s.hotels.List(ctx, q)
}

func (s *hotelService) Create(ctx context.Context, p domain.Principal, req domain.CreateHotelRequest) (*domain.Hotel, error) {
	if err := p.Require(domain.RoleSuperAdmin); err != nil {
		return nil, err
	}
	if err := req.Normalize(); err != nil {
		return nil, err
	}
	return s.hotels.Create(ctx, req)
}

func (s *hotelService) Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateHotelRequest) (*domain.Hotel, error) {
	if err := p.Require(domain.RoleSuperAdmin); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	return s.hotels.Update(ctx, id, req)
}
