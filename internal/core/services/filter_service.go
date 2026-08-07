package services

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type filterService struct {
	filterRepo ports.FilterRepository
}

func NewFilterService(filterRepo ports.FilterRepository) ports.FilterService {
	return &filterService{
		filterRepo: filterRepo,
	}
}

func (s *filterService) GetFilters(ctx context.Context) (*domain.FiltersResponse, error) {
	return s.filterRepo.GetFilters(ctx)
}
