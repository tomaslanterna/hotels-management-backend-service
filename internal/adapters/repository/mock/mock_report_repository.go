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

func (r *reportRepository) GetSummary(ctx context.Context, timeframe string) (*domain.ReportSummary, error) {
	total := 89
	if timeframe == "quarter" {
		total = 267
	}

	return &domain.ReportSummary{
		TotalIncidentsThisMonth:  total,
		AvgResolutionTimeMinutes: 38,
		MostAffectedSector:       "Habitaciones (Pisos 100 y 200)",
		ResolutionSuccessRate:    "94.3%",
	}, nil
}

func (r *reportRepository) GetRecurring(ctx context.Context, timeframe string) ([]domain.RecurringIncident, error) {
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
		{
			ID:                   "inc-3",
			Rank:                 3,
			Title:                "Puerta balcón no traba / cerradura dura",
			Category:             "Cerraduras y Accesos",
			Count:                15,
			Percentage:           17,
			CommonLocation:       "Habitaciones Piso 2 y 4",
			AvgResolutionMinutes: 30,
			HighlightColor:       "BLUE",
		},
	}, nil
}

func (r *reportRepository) GetSectors(ctx context.Context, timeframe string) ([]domain.SectorDistribution, error) {
	return []domain.SectorDistribution{
		{Sector: "Habitaciones", Count: 52, Percentage: 58},
		{Sector: "Cocina & Restaurant", Count: 20, Percentage: 22},
		{Sector: "Piscina & Gimnasio", Count: 17, Percentage: 20},
	}, nil
}
