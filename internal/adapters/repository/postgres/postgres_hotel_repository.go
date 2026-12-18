package postgres

import (
	"context"
	"database/sql"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type hotelRepository struct {
	db *sql.DB
}

func NewHotelRepository(db *sql.DB) ports.HotelRepository {
	return &hotelRepository{db: db}
}

const hotelCols = `id, name, slug, city, total_rooms, kitchens, timezone, active, created_at`
const errHotelNotFound = "hotel no encontrado"

func scanHotel(s scanner) (*domain.Hotel, error) {
	var h domain.Hotel
	var city sql.NullString
	if err := s.Scan(&h.ID, &h.Name, &h.Slug, &city, &h.TotalRooms, &h.Kitchens, &h.Timezone, &h.Active, &h.CreatedAt); err != nil {
		return nil, err
	}
	h.City = strPtr(city)
	return &h, nil
}

func (r *hotelRepository) List(ctx context.Context, q domain.PageQuery) (domain.Page[domain.Hotel], error) {
	limit := q.LimitOr(100, 500)
	var b setBuilder
	where := "true"
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.Hotel]{}, err
	}
	if cur != nil {
		where = "(name, id::text) > (" + b.arg(cur.Key) + ", " + b.arg(cur.ID) + ")"
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+hotelCols+` FROM hotels WHERE `+where+` ORDER BY name, id::text LIMIT `+b.arg(limit+1), b.args...)
	if err != nil {
		return domain.Page[domain.Hotel]{}, wrap(err, "listando hoteles")
	}
	defer rows.Close()
	page := domain.Page[domain.Hotel]{Items: []domain.Hotel{}}
	for rows.Next() {
		h, err := scanHotel(rows)
		if err != nil {
			return page, wrap(err, "leyendo hoteles")
		}
		page.Items = append(page.Items, *h)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.Cursor{Key: last.Name, ID: last.ID}.Encode()
	}
	return page, wrap(rows.Err(), "leyendo hoteles")
}

func (r *hotelRepository) GetByID(ctx context.Context, id string) (*domain.Hotel, error) {
	h, err := scanHotel(r.db.QueryRowContext(ctx, `SELECT `+hotelCols+` FROM hotels WHERE id = $1`, id))
	return h, wrap(mapErr(err, errHotelNotFound), "buscando hotel")
}

func (r *hotelRepository) Create(ctx context.Context, req domain.CreateHotelRequest) (*domain.Hotel, error) {
	var h *domain.Hotel
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var err error
		h, err = scanHotel(tx.QueryRowContext(ctx, `
			INSERT INTO hotels (name, slug, city, total_rooms, kitchens, timezone) VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING `+hotelCols, req.Name, req.Slug, nullStr(req.City), req.TotalRooms, req.KitchenCount(), req.Timezone))
		if err != nil {
			return mapErr(err, errHotelNotFound)
		}
		_, err = tx.ExecContext(ctx, `SELECT sigema_provision_hotel($1)`, h.ID)
		return err
	})
	return h, wrap(err, "creando hotel")
}

func (r *hotelRepository) Update(ctx context.Context, id string, req domain.UpdateHotelRequest) (*domain.Hotel, error) {
	var b setBuilder
	if req.Name != nil {
		b.add("name", strings.TrimSpace(*req.Name))
	}
	if req.City != nil {
		b.add("city", nullStr(req.City))
	}
	if req.TotalRooms != nil {
		b.add("total_rooms", *req.TotalRooms)
	}
	if req.Kitchens != nil {
		b.add("kitchens", *req.Kitchens)
	}
	if req.Timezone != nil {
		b.add("timezone", *req.Timezone)
	}
	if req.Active != nil {
		b.add("active", *req.Active)
	}
	if len(b.sets) == 0 {
		return r.GetByID(ctx, id)
	}
	where := b.arg(id)
	h, err := scanHotel(r.db.QueryRowContext(ctx, `UPDATE hotels SET `+strings.Join(b.sets, ", ")+` WHERE id = `+where+` RETURNING `+hotelCols, b.args...))
	return h, wrap(mapErr(err, errHotelNotFound), "actualizando hotel")
}
