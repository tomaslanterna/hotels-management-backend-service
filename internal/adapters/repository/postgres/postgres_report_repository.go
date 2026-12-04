package postgres

import (
	"context"
	"database/sql"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// reportRepository calcula los reportes desde las órdenes (ya no usa
// recurring_incidents).
type reportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) ports.ReportRepository {
	return &reportRepository{db: db}
}

// reportWhere: órdenes del hotel creadas en [$2, $3) (nil = sin límite).
const reportWhere = ` WHERE o.hotel_id = $1
	AND ($2::timestamptz IS NULL OR o.created_at_ts >= $2::timestamptz)
	AND ($3::timestamptz IS NULL OR o.created_at_ts < $3::timestamptz)`

// resolutionMinutes: minutos entre la creación y la resolución (solo resueltas).
const resolutionMinutes = `EXTRACT(EPOCH FROM (o.resolved_at - o.created_at_ts)) / 60`
const resolvedFilter = `FILTER (WHERE o.status = 'RESOLVED' AND o.resolved_at IS NOT NULL AND o.resolved_at >= o.created_at_ts)`

func rangeArgs(hotelID string, r domain.TimeRange) []any {
	var from, to any
	if r.From != nil {
		from = *r.From
	}
	if r.To != nil {
		to = *r.To
	}
	return []any{hotelID, from, to}
}

func (r *reportRepository) Stats(ctx context.Context, hotelID string, rng domain.TimeRange) (domain.OrderStats, error) {
	var st domain.OrderStats
	var avg sql.NullFloat64
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE o.status = 'RESOLVED'),
		       count(*) FILTER (WHERE o.status IN ('PENDING', 'IN_PROGRESS')),
		       avg(`+resolutionMinutes+`) `+resolvedFilter+`
		FROM orders o`+reportWhere, rangeArgs(hotelID, rng)...).Scan(&st.Total, &st.Resolved, &st.Open, &avg)
	if err != nil {
		return st, wrap(err, "calculando totales")
	}
	st.AvgResolutionMinutes = floatPtr(avg)
	return st, nil
}

func (r *reportRepository) ByFailureType(ctx context.Context, hotelID string, rng domain.TimeRange, limit int) ([]domain.FailureTypeStat, error) {
	args := append(rangeArgs(hotelID, rng), limit)
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.failure_type_id,
		       COALESCE(ft.name, NULLIF(btrim(o.failure_type), ''), 'Sin tipo') AS name,
		       count(*) AS n,
		       avg(`+resolutionMinutes+`) `+resolvedFilter+`,
		       mode() WITHIN GROUP (ORDER BY COALESCE(s.name, NULLIF(split_part(o.location, ' - ', 1), ''), 'Sin sector'))
		FROM orders o
		LEFT JOIN failure_types ft ON ft.id = o.failure_type_id
		LEFT JOIN sectors s ON s.id = o.sector_id`+reportWhere+`
		GROUP BY 1, 2
		ORDER BY n DESC, name
		LIMIT $4`, args...)
	if err != nil {
		return nil, wrap(err, "agrupando por tipo de falla")
	}
	defer rows.Close()
	out := []domain.FailureTypeStat{}
	for rows.Next() {
		var st domain.FailureTypeStat
		var id, top sql.NullString
		var avg sql.NullFloat64
		if err := rows.Scan(&id, &st.Name, &st.Count, &avg, &top); err != nil {
			return nil, wrap(err, "leyendo tipos de falla")
		}
		st.FailureTypeID, st.AvgResolutionMinutes, st.TopSector = strPtr(id), floatPtr(avg), top.String
		out = append(out, st)
	}
	return out, wrap(rows.Err(), "leyendo tipos de falla")
}

func (r *reportRepository) BySector(ctx context.Context, hotelID string, rng domain.TimeRange) ([]domain.SectorStat, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.sector_id,
		       COALESCE(s.name, NULLIF(split_part(o.location, ' - ', 1), ''), 'Sin sector') AS name,
		       count(*) AS n
		FROM orders o
		LEFT JOIN sectors s ON s.id = o.sector_id`+reportWhere+`
		GROUP BY 1, 2
		ORDER BY n DESC, name
		LIMIT 200`, rangeArgs(hotelID, rng)...)
	if err != nil {
		return nil, wrap(err, "agrupando por sector")
	}
	defer rows.Close()
	out := []domain.SectorStat{}
	for rows.Next() {
		var st domain.SectorStat
		var id sql.NullString
		if err := rows.Scan(&id, &st.Name, &st.Count); err != nil {
			return nil, wrap(err, "leyendo sectores")
		}
		st.SectorID = strPtr(id)
		out = append(out, st)
	}
	return out, wrap(rows.Err(), "leyendo sectores")
}

// OrderFacts: órdenes para los indicadores. Excluye las rechazadas. El
// "respondida" es el primer cambio de estado a En proceso o Resuelta.
func (r *reportRepository) OrderFacts(ctx context.Context, hotelID string, from, to time.Time, limit int) ([]domain.OrderFact, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT o.id, o.created_at_ts, o.status, o.priority,
		       COALESCE(o.sector_id::text, split_part(o.location, ' - ', 1)),
		       COALESCE(s.name, split_part(o.location, ' - ', 1)),
		       COALESCE(o.place_detail, ''),
		       COALESCE(o.failure_type_id::text, o.failure_type, ''),
		       COALESCE(ft.name, o.failure_type, ''),
		       (SELECT min(e.created_at) FROM order_events e
		         WHERE e.order_id = o.id AND e.hotel_id = o.hotel_id
		           AND e.kind = 'STATUS_CHANGED' AND e.to_status IN ('IN_PROGRESS', 'RESOLVED')),
		       o.resolved_at, o.room_out_of_service
		FROM orders o
		LEFT JOIN sectors s ON s.id = o.sector_id
		LEFT JOIN failure_types ft ON ft.id = o.failure_type_id
		WHERE o.hotel_id = $1 AND o.status <> 'REJECTED' AND o.created_at_ts IS NOT NULL
		  AND o.created_at_ts < $3
		  AND (o.created_at_ts >= $2 OR o.resolved_at IS NULL OR o.resolved_at >= $2)
		ORDER BY o.created_at_ts DESC
		LIMIT $4`, hotelID, from, to, limit)
	if err != nil {
		return nil, wrap(err, "leyendo órdenes para indicadores")
	}
	defer rows.Close()
	out := []domain.OrderFact{}
	for rows.Next() {
		var f domain.OrderFact
		var responded, resolved sql.NullTime
		if err := rows.Scan(&f.ID, &f.CreatedAt, &f.Status, &f.Priority, &f.SectorKey, &f.Sector, &f.Place,
			&f.FailureTypeKey, &f.FailureType, &responded, &resolved, &f.RoomOutOfService); err != nil {
			return nil, wrap(err, "leyendo órdenes para indicadores")
		}
		if responded.Valid {
			f.RespondedAt = &responded.Time
		}
		if resolved.Valid {
			f.ResolvedAt = &resolved.Time
		}
		out = append(out, f)
	}
	return out, wrap(rows.Err(), "leyendo órdenes para indicadores")
}
