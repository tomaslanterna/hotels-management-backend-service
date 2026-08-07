package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type filterRepository struct {
	db *sql.DB
}

func NewFilterRepository(db *sql.DB) ports.FilterRepository {
	return &filterRepository{db: db}
}

func (r *filterRepository) GetFilters(ctx context.Context) (*domain.FiltersResponse, error) {
	query := `SELECT category, val, label FROM filter_options ORDER BY id ASC;`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo opciones de filtros de PostgreSQL: %w", err)
	}
	defer rows.Close()

	resp := &domain.FiltersResponse{
		StatusOptions:      []domain.Option{},
		PriorityOptions:    []domain.Option{},
		LocationOptions:    []domain.Option{},
		FailureTypeOptions: []domain.Option{},
	}

	for rows.Next() {
		var cat, val, label string
		if err := rows.Scan(&cat, &val, &label); err != nil {
			continue
		}
		opt := domain.Option{Value: val, Label: label}
		switch cat {
		case "STATUS":
			resp.StatusOptions = append(resp.StatusOptions, opt)
		case "PRIORITY":
			resp.PriorityOptions = append(resp.PriorityOptions, opt)
		case "LOCATION":
			resp.LocationOptions = append(resp.LocationOptions, opt)
		case "FAILURE_TYPE":
			resp.FailureTypeOptions = append(resp.FailureTypeOptions, opt)
		}
	}

	return resp, nil
}
