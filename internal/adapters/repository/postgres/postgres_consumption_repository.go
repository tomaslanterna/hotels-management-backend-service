package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

const errReadingNotFound = "lectura no encontrada"

type consumptionRepository struct {
	db *sql.DB
}

func NewConsumptionRepository(db *sql.DB) ports.ConsumptionRepository {
	return &consumptionRepository{db: db}
}

func (r *consumptionRepository) Meters(ctx context.Context, hotelID string, includeInactive bool) ([]domain.Meter, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, kind, name, unit, position, active FROM meters
		WHERE hotel_id = $1 AND (active OR $2) ORDER BY position, lower(name), id LIMIT 50`, hotelID, includeInactive)
	if err != nil {
		return nil, wrap(err, "listando medidores")
	}
	defer rows.Close()
	out := []domain.Meter{}
	for rows.Next() {
		var m domain.Meter
		if err := rows.Scan(&m.ID, &m.Kind, &m.Name, &m.Unit, &m.Position, &m.Active); err != nil {
			return nil, wrap(err, "leyendo medidores")
		}
		out = append(out, m)
	}
	return out, wrap(rows.Err(), "leyendo medidores")
}

// readingsQuery calcula con LEAD() la lectura siguiente de cada medidor. La
// ventana incluye la primera lectura posterior a "to" para que el último día
// del rango también tenga consumo.
const readingsQuery = `
WITH bounds AS (
    SELECT $2::date AS f,
           COALESCE((SELECT min(local_date) FROM consumption_readings WHERE hotel_id = $1 AND local_date > $3::date), $3::date) AS t
), x AS (
    SELECT c.id, c.local_date, c.occupied_rooms, c.recorded_by, COALESCE(u.name, '') AS recorded_by_name,
           c.recorded_at, c.notes, m.id AS meter_id, m.kind, m.name, m.unit, m.position, mr.value, mr.meter_replaced,
           LEAD(c.local_date) OVER w AS next_date,
           LEAD(mr.value) OVER w AS next_value,
           LEAD(mr.meter_replaced) OVER w AS next_replaced
    FROM consumption_readings c
    CROSS JOIN bounds
    JOIN meter_readings mr ON mr.reading_id = c.id AND mr.hotel_id = c.hotel_id
    JOIN meters m ON m.id = mr.meter_id
    LEFT JOIN users u ON u.id = c.recorded_by
    WHERE c.hotel_id = $1 AND c.local_date BETWEEN bounds.f AND bounds.t
    WINDOW w AS (PARTITION BY mr.meter_id ORDER BY c.local_date)
)
SELECT id, local_date, occupied_rooms, recorded_by, recorded_by_name, recorded_at, notes,
       meter_id, kind, name, unit, value, meter_replaced, next_date, next_value, next_replaced
FROM x
WHERE local_date <= $3::date
ORDER BY local_date DESC, position, meter_id
LIMIT 5000`

func (r *consumptionRepository) List(ctx context.Context, hotelID string, from, to domain.Date) ([]domain.ConsumptionReading, error) {
	rows, err := r.db.QueryContext(ctx, readingsQuery, hotelID, string(from), string(to))
	if err != nil {
		return nil, wrap(err, "listando consumos")
	}
	defer rows.Close()
	out := []domain.ConsumptionReading{}
	for rows.Next() {
		var c domain.ConsumptionReading
		var m domain.MeterReading
		var date time.Time
		var notes sql.NullString
		var nextDate sql.NullTime
		var nextValue sql.NullFloat64
		var nextReplaced sql.NullBool
		if err := rows.Scan(&c.ID, &date, &c.OccupiedRooms, &c.RecordedByID, &c.RecordedByName, &c.RecordedAt, &notes,
			&m.MeterID, &m.Kind, &m.Name, &m.Unit, &m.Value, &m.MeterReplaced, &nextDate, &nextValue, &nextReplaced); err != nil {
			return nil, wrap(err, "leyendo consumos")
		}
		if nextDate.Valid && nextValue.Valid {
			m.Next = &domain.MeterNeighbor{Date: domain.DateOf(nextDate.Time), Value: nextValue.Float64, Replaced: nextReplaced.Bool}
		}
		if n := len(out); n > 0 && out[n-1].ID == c.ID {
			out[n-1].Readings = append(out[n-1].Readings, m)
			continue
		}
		c.Date = domain.DateOf(date)
		c.Notes = strPtr(notes)
		c.Readings = []domain.MeterReading{m}
		out = append(out, c)
	}
	return out, wrap(rows.Err(), "leyendo consumos")
}

func (r *consumptionRepository) one(ctx context.Context, hotelID string, date time.Time) (*domain.ConsumptionReading, error) {
	d := domain.DateOf(date)
	list, err := r.List(ctx, hotelID, d, d)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, domain.NotFound(errReadingNotFound)
	}
	return &list[0], nil
}

func (r *consumptionRepository) Get(ctx context.Context, hotelID, id string) (*domain.ConsumptionReading, error) {
	var date time.Time
	err := r.db.QueryRowContext(ctx, `SELECT local_date FROM consumption_readings WHERE hotel_id = $1 AND id = $2`, hotelID, id).Scan(&date)
	if err != nil {
		return nil, wrap(mapErr(err, errReadingNotFound), "buscando lectura")
	}
	return r.one(ctx, hotelID, date)
}

func (r *consumptionRepository) Latest(ctx context.Context, hotelID string) (*domain.ConsumptionReading, error) {
	var date sql.NullTime
	if err := r.db.QueryRowContext(ctx, `SELECT max(local_date) FROM consumption_readings WHERE hotel_id = $1`, hotelID).Scan(&date); err != nil {
		return nil, wrap(err, "buscando última lectura")
	}
	if !date.Valid {
		return nil, nil
	}
	return r.one(ctx, hotelID, date.Time)
}

// neighbors devuelve la lectura más cercana antes (dir "<") o después (">") de la fecha, por medidor.
func neighbors(ctx context.Context, tx *sql.Tx, hotelID string, date domain.Date, dir string) (map[string]domain.MeterNeighbor, error) {
	order := "DESC"
	if dir == ">" {
		order = "ASC"
	}
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT DISTINCT ON (mr.meter_id) mr.meter_id, c.local_date, mr.value, mr.meter_replaced
		FROM meter_readings mr
		JOIN consumption_readings c ON c.id = mr.reading_id
		WHERE mr.hotel_id = $1 AND c.hotel_id = $1 AND c.local_date %s $2::date
		ORDER BY mr.meter_id, c.local_date %s
		LIMIT 50`, dir, order), hotelID, string(date))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]domain.MeterNeighbor{}
	for rows.Next() {
		var id string
		var d time.Time
		var n domain.MeterNeighbor
		if err := rows.Scan(&id, &d, &n.Value, &n.Replaced); err != nil {
			return nil, err
		}
		n.Date = domain.DateOf(d)
		out[id] = n
	}
	return out, rows.Err()
}

func (r *consumptionRepository) Create(ctx context.Context, c domain.NewConsumptionReading, check func(prev, next map[string]domain.MeterNeighbor) error) (bool, error) {
	created := false
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		// Una carga por hotel a la vez: la validación contra la lectura anterior y
		// la siguiente no puede quedar vieja.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('sigema:consumption:' || $1))`, c.HotelID); err != nil {
			return err
		}
		var owner string
		err := tx.QueryRowContext(ctx, `SELECT hotel_id FROM consumption_readings WHERE id = $1`, c.ID).Scan(&owner)
		switch {
		case err == nil && strings.EqualFold(owner, c.HotelID):
			return nil // reintento
		case err == nil:
			return domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
		case err != sql.ErrNoRows:
			return err
		}
		var other string
		err = tx.QueryRowContext(ctx, `SELECT id FROM consumption_readings WHERE hotel_id = $1 AND local_date = $2`, c.HotelID, string(c.Date)).Scan(&other)
		if err == nil {
			return domain.Conflict("DUPLICATE", "ya hay una lectura cargada para ese día")
		} else if err != sql.ErrNoRows {
			return err
		}
		prev, err := neighbors(ctx, tx, c.HotelID, c.Date, "<")
		if err != nil {
			return err
		}
		next, err := neighbors(ctx, tx, c.HotelID, c.Date, ">")
		if err != nil {
			return err
		}
		if err := check(prev, next); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO consumption_readings (id, hotel_id, local_date, occupied_rooms, recorded_by, recorded_at, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			c.ID, c.HotelID, string(c.Date), c.OccupiedRooms, c.RecordedBy, c.RecordedAt, nullStr(c.Notes)); err != nil {
			return mapErr(err, errReadingNotFound)
		}
		var b setBuilder
		reading, hotel := b.arg(c.ID), b.arg(c.HotelID)
		vals := make([]string, 0, len(c.Values))
		for _, v := range c.Values {
			vals = append(vals, fmt.Sprintf("(%s, %s, %s, %s, %s)", reading, hotel, b.arg(v.MeterID), b.arg(v.Value), b.arg(v.Replaced)))
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meter_readings (reading_id, hotel_id, meter_id, value, meter_replaced) VALUES `+
			strings.Join(vals, ", "), b.args...); err != nil {
			return mapErr(err, errReadingNotFound)
		}
		created = true
		return nil
	})
	return created, wrap(err, "guardando lectura")
}
