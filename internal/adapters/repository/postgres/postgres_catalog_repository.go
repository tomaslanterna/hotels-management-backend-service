package postgres

import (
	"context"
	"database/sql"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type catalogRepository struct {
	db *sql.DB
}

func NewCatalogRepository(db *sql.DB) ports.CatalogRepository {
	return &catalogRepository{db: db}
}

func catalogTable(kind domain.CatalogKind) (table, notFound string) {
	if kind == domain.CatalogFailureType {
		return "failure_types", "tipo de falla no encontrado"
	}
	return "sectors", "sector no encontrado"
}

const catalogCols = `id, name, position, active`

func scanCatalog(s scanner) (*domain.CatalogItem, error) {
	var c domain.CatalogItem
	if err := s.Scan(&c.ID, &c.Name, &c.Position, &c.Active); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *catalogRepository) List(ctx context.Context, kind domain.CatalogKind, hotelID string, includeInactive bool) ([]domain.CatalogItem, error) {
	table, _ := catalogTable(kind)
	rows, err := r.db.QueryContext(ctx, `SELECT `+catalogCols+` FROM `+table+`
		WHERE hotel_id = $1 AND (active OR $2) ORDER BY position, lower(name) LIMIT 500`, hotelID, includeInactive)
	if err != nil {
		return nil, wrap(err, "listando "+table)
	}
	defer rows.Close()
	out := []domain.CatalogItem{}
	for rows.Next() {
		c, err := scanCatalog(rows)
		if err != nil {
			return nil, wrap(err, "leyendo "+table)
		}
		out = append(out, *c)
	}
	return out, wrap(rows.Err(), "leyendo "+table)
}

func (r *catalogRepository) GetByID(ctx context.Context, kind domain.CatalogKind, hotelID, id string) (*domain.CatalogItem, error) {
	table, nf := catalogTable(kind)
	c, err := scanCatalog(r.db.QueryRowContext(ctx, `SELECT `+catalogCols+` FROM `+table+` WHERE hotel_id = $1 AND id = $2`, hotelID, id))
	return c, wrap(mapErr(err, nf), "buscando en "+table)
}

func (r *catalogRepository) FindByName(ctx context.Context, kind domain.CatalogKind, hotelID, name string) (*domain.CatalogItem, error) {
	table, nf := catalogTable(kind)
	c, err := scanCatalog(r.db.QueryRowContext(ctx, `SELECT `+catalogCols+` FROM `+table+` WHERE hotel_id = $1 AND lower(name) = lower($2)`, hotelID, strings.TrimSpace(name)))
	return c, wrap(mapErr(err, nf), "buscando en "+table)
}

func (r *catalogRepository) Create(ctx context.Context, kind domain.CatalogKind, hotelID string, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	table, nf := catalogTable(kind)
	pos := 0
	if req.Position != nil {
		pos = *req.Position
	}
	c, err := scanCatalog(r.db.QueryRowContext(ctx, `
		INSERT INTO `+table+` (hotel_id, name, position) VALUES ($1, $2,
			CASE WHEN $3 > 0 THEN $3 ELSE (SELECT COALESCE(max(position), 0) + 1 FROM `+table+` WHERE hotel_id = $1) END)
		RETURNING `+catalogCols, hotelID, *req.Name, pos))
	return c, wrap(mapErr(err, nf), "creando en "+table)
}

func (r *catalogRepository) Update(ctx context.Context, kind domain.CatalogKind, hotelID, id string, req domain.CatalogItemRequest) (*domain.CatalogItem, error) {
	table, nf := catalogTable(kind)
	var b setBuilder
	if req.Name != nil {
		b.add("name", *req.Name)
	}
	if req.Position != nil {
		b.add("position", *req.Position)
	}
	if req.Active != nil {
		b.add("active", *req.Active)
	}
	if len(b.sets) == 0 {
		return r.GetByID(ctx, kind, hotelID, id)
	}
	where := "hotel_id = " + b.arg(hotelID) + " AND id = " + b.arg(id)
	c, err := scanCatalog(r.db.QueryRowContext(ctx, `UPDATE `+table+` SET `+strings.Join(b.sets, ", ")+` WHERE `+where+` RETURNING `+catalogCols, b.args...))
	return c, wrap(mapErr(err, nf), "actualizando "+table)
}
