package mock

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type reportRepository struct{ s *Store }

func NewReportRepository(s *Store) ports.ReportRepository { return &reportRepository{s: s} }

func (r *reportRepository) GetSummary(_ context.Context, hotelID, _ string) (*domain.ReportSummary, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	sum := &domain.ReportSummary{MostAffectedSector: "Sin datos de sector", ResolutionSuccessRate: "0.0%"}
	for _, o := range r.s.orders {
		if o.hotelID == hotelID {
			sum.TotalIncidentsThisMonth++
		}
	}
	return sum, nil
}

func (r *reportRepository) GetRecurring(_ context.Context, hotelID, _ string) ([]domain.RecurringIncident, error) {
	return []domain.RecurringIncident{}, nil
}

func (r *reportRepository) GetSectors(_ context.Context, hotelID, _ string) ([]domain.SectorDistribution, error) {
	return []domain.SectorDistribution{}, nil
}
