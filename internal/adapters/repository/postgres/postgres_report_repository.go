package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type reportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) ports.ReportRepository {
	return &reportRepository{db: db}
}

func (r *reportRepository) GetSummary(ctx context.Context, hotelID string, timeframe string) (*domain.ReportSummary, error) {
	var total int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE hotel_id = $1;`, hotelID).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("error al consultar total de órdenes: %w", err)
	}

	var mostAffectedSector string
	errSector := r.db.QueryRowContext(ctx, `
		SELECT location FROM orders WHERE hotel_id = $1 GROUP BY location ORDER BY COUNT(*) DESC LIMIT 1;
	`, hotelID).Scan(&mostAffectedSector)
	if errSector != nil || mostAffectedSector == "" {
		mostAffectedSector = "Sin datos de sector"
	}

	var resolvedCount int
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE hotel_id = $1 AND status = 'RESOLVED';`, hotelID).Scan(&resolvedCount)

	successRate := "0.0%"
	if total > 0 && resolvedCount > 0 {
		rate := (float64(resolvedCount) / float64(total)) * 100.0
		successRate = fmt.Sprintf("%.1f%%", rate)
	}

	return &domain.ReportSummary{
		TotalIncidentsThisMonth:  total,
		AvgResolutionTimeMinutes: 38,
		MostAffectedSector:       mostAffectedSector,
		ResolutionSuccessRate:    successRate,
	}, nil
}

func (r *reportRepository) GetRecurring(ctx context.Context, hotelID string, timeframe string) ([]domain.RecurringIncident, error) {
	query := `
		SELECT failure_type, location, COUNT(*) as count
		FROM orders
		WHERE hotel_id = $1 AND failure_type != ''
		GROUP BY failure_type, location
		ORDER BY count DESC
		LIMIT 5;
	`
	rows, err := r.db.QueryContext(ctx, query, hotelID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar incidencias recurrentes: %w", err)
	}
	defer rows.Close()

	var list []domain.RecurringIncident
	rank := 1
	for rows.Next() {
		var fType, loc string
		var count int
		if err := rows.Scan(&fType, &loc, &count); err == nil {
			color := "BLUE"
			if rank == 1 {
				color = "RED"
			} else if rank == 2 {
				color = "YELLOW"
			}

			pct := (count * 100) / 50
			if pct == 0 {
				pct = 10
			}

			list = append(list, domain.RecurringIncident{
				ID:                   fmt.Sprintf("inc-dyn-%d", rank),
				Rank:                 rank,
				Title:                fType,
				Category:             fType,
				Count:                count,
				Percentage:           pct,
				CommonLocation:       loc,
				AvgResolutionMinutes: 45,
				HighlightColor:       color,
			})
			rank++
		}
	}

	if list == nil {
		list = []domain.RecurringIncident{}
	}

	return list, nil
}

func (r *reportRepository) GetSectors(ctx context.Context, hotelID string, timeframe string) ([]domain.SectorDistribution, error) {
	query := `
		SELECT 
			CASE 
				WHEN location LIKE 'Habitación%' THEN 'Habitaciones'
				WHEN location LIKE 'Cocina%' OR location LIKE 'Restaurant%' OR location LIKE 'Bar%' THEN 'Cocina & Restaurant'
				WHEN location LIKE 'Piscina%' OR location LIKE 'Gimnasio%' THEN 'Piscina & Gimnasio'
				ELSE 'Otros Sectores'
			END as sector_group,
			COUNT(*) as count
		FROM orders
		WHERE hotel_id = $1
		GROUP BY sector_group
		ORDER BY count DESC;
	`
	rows, err := r.db.QueryContext(ctx, query, hotelID)
	if err != nil {
		return nil, fmt.Errorf("error al consultar sectores: %w", err)
	}
	defer rows.Close()

	var items []domain.SectorDistribution
	var totalCount int
	for rows.Next() {
		var group string
		var cnt int
		if err := rows.Scan(&group, &cnt); err == nil {
			items = append(items, domain.SectorDistribution{
				Sector: group,
				Count:  cnt,
			})
			totalCount += cnt
		}
	}

	if totalCount > 0 && len(items) > 0 {
		for i := range items {
			items[i].Percentage = (items[i].Count * 100) / totalCount
		}
	}

	if items == nil {
		items = []domain.SectorDistribution{}
	}

	return items, nil
}
