package mock

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type reportRepository struct{}

func NewReportRepository() ports.ReportRepository {
	return &reportRepository{}
}

func (r *reportRepository) GetSummary(ctx context.Context) (*domain.ReportSummary, error) {
	return &domain.ReportSummary{
		TotalIncidentsThisMonth:  89,
		AvgResolutionTimeMinutes: 38,
		MostAffectedSector:       "Habitaciones (Pisos 100 y 200)",
		ResolutionSuccessRate:    "94.3%",
	}, nil
}

func (r *reportRepository) GetRecurring(ctx context.Context) ([]domain.RecurringIncident, error) {
	return []domain.RecurringIncident{
		{
			ID:                   "inc-1",
			Rank:                 1,
			Title:                "Fuga de agua / inodoro goteando",
			Category:             "Baño y Fontanería",
			Count:                34,
			Percentage:           38,
			CommonLocation:       "Habitaciones Pisos 1 y 2",
			AvgResolutionMinutes: 40,
			HighlightColor:       "RED",
		},
		{
			ID:                   "inc-2",
			Rank:                 2,
			Title:                "Aire acondicionado no enfría / split ruidoso",
			Category:             "Aire Acondicionado y Clima",
			Count:                22,
			Percentage:           25,
			CommonLocation:       "Habitaciones Piso 3 y Gym",
			AvgResolutionMinutes: 65,
			HighlightColor:       "YELLOW",
		},
	}, nil
}
