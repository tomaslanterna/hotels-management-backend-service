package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type orderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) ports.OrderRepository {
	return &orderRepository{db: db}
}

const errOrderNotFound = "orden no encontrada"

const orderSelect = `
SELECT o.id, COALESCE(o.number, 0), COALESCE(o.created_at_ts, now()), o.updated_at, o.resolved_at,
       o.status, o.priority, o.sector_id, COALESCE(s.name, split_part(o.location, ' - ', 1)), o.place_detail, o.location,
       o.failure_type_id, COALESCE(ft.name, o.failure_type), o.description, o.observations,
       o.applicant_id, o.applicant_name, o.assigned_to, o.operator_name, o.photo_base64, o.room_out_of_service
FROM orders o
LEFT JOIN sectors s ON s.id = o.sector_id
LEFT JOIN failure_types ft ON ft.id = o.failure_type_id`

func scanOrder(sc scanner) (*domain.Order, error) {
	var o domain.Order
	var updated, resolved sql.NullTime
	var sectorID, place, ftID, applicantID, assigned, operator, photo sql.NullString
	if err := sc.Scan(&o.ID, &o.Number, &o.CreatedAt, &updated, &resolved, &o.Status, &o.Priority,
		&sectorID, &o.Sector, &place, &o.Location, &ftID, &o.FailureType, &o.Description, &o.Observations,
		&applicantID, &o.ApplicantName, &assigned, &operator, &photo, &o.RoomOutOfService); err != nil {
		return nil, err
	}
	if updated.Valid {
		o.UpdatedAt = &updated.Time
	}
	if resolved.Valid {
		o.ResolvedAt = &resolved.Time
	}
	o.SectorID, o.PlaceDetail, o.FailureTypeID = strPtr(sectorID), strPtr(place), strPtr(ftID)
	o.ApplicantID, o.AssignedToID, o.OperatorName, o.PhotoBase64 = strPtr(applicantID), strPtr(assigned), strPtr(operator), strPtr(photo)
	return &o, nil
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *orderRepository) List(ctx context.Context, hotelID string, f domain.OrderFilter, q domain.PageQuery) (domain.Page[domain.Order], error) {
	limit := q.LimitOr(100, 5000)
	var b setBuilder
	where := []string{"o.hotel_id = " + b.arg(hotelID)}
	if f.Status != "" && !strings.EqualFold(f.Status, "ALL") {
		where = append(where, "o.status = "+b.arg(strings.ToUpper(f.Status)))
	}
	if f.Priority != "" && !strings.EqualFold(f.Priority, "ALL") {
		if pr, ok := domain.ParsePriority(f.Priority); ok {
			where = append(where, "o.priority = "+b.arg(string(pr)))
		} else {
			where = append(where, "false")
		}
	}
	if f.SectorID != "" {
		where = append(where, "o.sector_id::text = "+b.arg(f.SectorID))
	}
	if f.Location != "" && !strings.EqualFold(f.Location, "ALL") {
		a := b.arg(f.Location)
		where = append(where, "(lower(s.name) = lower("+a+") OR o.location ILIKE '%' || "+b.arg(likeEscape(f.Location))+" || '%')")
	}
	if f.FailureTypeID != "" {
		where = append(where, "o.failure_type_id::text = "+b.arg(f.FailureTypeID))
	}
	if f.FailureType != "" && !strings.EqualFold(f.FailureType, "ALL") {
		where = append(where, "lower(COALESCE(ft.name, o.failure_type)) = lower("+b.arg(f.FailureType)+")")
	}
	if f.AssignedTo != "" {
		where = append(where, "o.assigned_to = "+b.arg(f.AssignedTo))
	}
	if f.ApplicantID != "" {
		where = append(where, "o.applicant_id = "+b.arg(f.ApplicantID))
	}
	if f.From != nil {
		where = append(where, "o.created_at_ts >= "+b.arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "o.created_at_ts < "+b.arg(*f.To))
	}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.Order]{}, err
	}
	if cur != nil {
		t, err := cur.Time()
		if err != nil {
			return domain.Page[domain.Order]{}, err
		}
		where = append(where, "(COALESCE(o.created_at_ts, now()), o.id) < ("+b.arg(t)+", "+b.arg(cur.ID)+")")
	}
	query := orderSelect + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY COALESCE(o.created_at_ts, now()) DESC, o.id DESC LIMIT ` + b.arg(limit+1)
	rows, err := r.db.QueryContext(ctx, query, b.args...)
	if err != nil {
		return domain.Page[domain.Order]{}, wrap(err, "listando órdenes")
	}
	defer rows.Close()
	page := domain.Page[domain.Order]{Items: []domain.Order{}}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return page, wrap(err, "leyendo órdenes")
		}
		page.Items = append(page.Items, *o)
	}
	if err := rows.Err(); err != nil {
		return page, wrap(err, "leyendo órdenes")
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.TimeCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func (r *orderRepository) Get(ctx context.Context, hotelID, id string) (*domain.Order, error) {
	return getOrder(ctx, r.db, hotelID, id, false)
}

func getOrder(ctx context.Context, q queryer, hotelID, id string, lock bool) (*domain.Order, error) {
	query := orderSelect + ` WHERE o.hotel_id = $1 AND o.id = $2`
	if lock {
		query += ` FOR UPDATE OF o`
	}
	o, err := scanOrder(q.QueryRowContext(ctx, query, hotelID, id))
	return o, wrap(mapErr(err, errOrderNotFound), "buscando orden")
}

func (r *orderRepository) Create(ctx context.Context, n domain.NewOrder) (*domain.Order, error) {
	var out *domain.Order
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		// número siguiente: la fila del contador queda bloqueada hasta el commit,
		// así dos creaciones en paralelo nunca reciben el mismo número.
		var number int
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO hotel_counters (hotel_id, name, value) VALUES ($1, 'ORDER', 1)
			ON CONFLICT (hotel_id, name) DO UPDATE SET value = hotel_counters.value + 1
			RETURNING value`, n.HotelID).Scan(&number); err != nil {
			return err
		}
		var resolvedAt any
		if n.Status == domain.StatusResolved {
			resolvedAt = n.CreatedAt
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO orders (id, hotel_id, number, created_at, created_at_ts, updated_at, resolved_at, status, priority,
			                    sector_id, place_detail, location, failure_type_id, failure_type, description, observations,
			                    applicant_id, applicant_name, assigned_to, operator_name, photo_base64, room_out_of_service)
			VALUES ($1, $2, $3, $4, $5, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
			n.ID, n.HotelID, number, n.CreatedAt.UTC().Format(time.RFC3339), n.CreatedAt, resolvedAt, string(n.Status), string(n.Priority),
			nullStr(n.SectorID), nullStr(n.PlaceDetail), n.Location, nullStr(n.FailureTypeID), n.FailureType, n.Description, n.Observations,
			nullStr(n.ApplicantID), n.ApplicantName, nullStr(n.AssignedToID), nullStr(n.OperatorName), nullStr(n.PhotoBase64), n.RoomOutOfService); err != nil {
			return mapErr(err, errOrderNotFound)
		}
		to := n.Status
		if err := insertOrderEvents(ctx, tx, n.HotelID, n.ID, []domain.NewOrderEvent{{
			Kind: domain.EventCreated, ToStatus: &to, AssignedToID: n.AssignedToID, ActorID: n.ActorID, ActorName: n.ActorName, CreatedAt: n.CreatedAt,
		}}); err != nil {
			return err
		}
		var err error
		out, err = getOrder(ctx, tx, n.HotelID, n.ID, false)
		return err
	})
	return out, wrap(err, "creando orden")
}

func insertOrderEvents(ctx context.Context, tx *sql.Tx, hotelID, orderID string, events []domain.NewOrderEvent) error {
	for _, e := range events {
		var from, to any
		if e.FromStatus != nil {
			from = string(*e.FromStatus)
		}
		if e.ToStatus != nil {
			to = string(*e.ToStatus)
		}
		var actor any
		if e.ActorID != "" {
			actor = e.ActorID
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_events (hotel_id, order_id, kind, from_status, to_status, assigned_to, actor_id, actor_name, comment, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			hotelID, orderID, string(e.Kind), from, to, nullStr(e.AssignedToID), actor, e.ActorName, nullStr(e.Comment), e.CreatedAt); err != nil {
			return mapErr(err, errOrderNotFound)
		}
	}
	return nil
}

func (r *orderRepository) Update(ctx context.Context, hotelID, id string, change func(domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error)) (*domain.Order, error) {
	var out *domain.Order
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		cur, err := getOrder(ctx, tx, hotelID, id, true)
		if err != nil {
			return err
		}
		patch, events, err := change(*cur)
		if err != nil {
			return err
		}
		if patch == nil {
			out = cur
			return nil
		}
		var b setBuilder
		b.add("updated_at", patch.UpdatedAt)
		if patch.Status != nil {
			b.add("status", string(*patch.Status))
		}
		if patch.Priority != nil {
			b.add("priority", string(*patch.Priority))
		}
		if patch.Location != nil {
			b.add("location", *patch.Location)
			b.add("sector_id", nullStr(patch.SectorID))
			b.add("place_detail", nullStr(patch.PlaceDetail))
		}
		if patch.FailureType != nil {
			b.add("failure_type", *patch.FailureType)
			b.add("failure_type_id", nullStr(patch.FailureTypeID))
		}
		if patch.Description != nil {
			b.add("description", *patch.Description)
		}
		if patch.Observations != nil {
			b.add("observations", *patch.Observations)
		}
		if patch.ApplicantName != nil {
			b.add("applicant_name", *patch.ApplicantName)
		}
		if patch.ClearAssignment {
			b.add("assigned_to", nil)
			b.add("operator_name", nil)
		} else if patch.AssignedToID != nil {
			b.add("assigned_to", *patch.AssignedToID)
			b.add("operator_name", nullStr(patch.OperatorName))
		}
		if patch.ClearResolvedAt {
			b.add("resolved_at", nil)
		} else if patch.ResolvedAt != nil {
			b.add("resolved_at", *patch.ResolvedAt)
		}
		if patch.PhotoBase64 != nil {
			b.add("photo_base64", *patch.PhotoBase64)
		}
		if patch.RoomOutOfService != nil {
			b.add("room_out_of_service", *patch.RoomOutOfService)
		}
		where := "hotel_id = " + b.arg(hotelID) + " AND id = " + b.arg(id)
		if _, err := tx.ExecContext(ctx, `UPDATE orders SET `+strings.Join(b.sets, ", ")+` WHERE `+where, b.args...); err != nil {
			return mapErr(err, errOrderNotFound)
		}
		if err := insertOrderEvents(ctx, tx, hotelID, id, events); err != nil {
			return err
		}
		out, err = getOrder(ctx, tx, hotelID, id, false)
		return err
	})
	return out, wrap(err, "actualizando orden")
}

func (r *orderRepository) ListEvents(ctx context.Context, hotelID, orderID string) ([]domain.OrderEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.id, e.order_id, e.kind, e.from_status, e.to_status, e.assigned_to, u.name,
		       e.actor_id, COALESCE(e.actor_name, a.name, ''), e.comment, e.created_at
		FROM order_events e
		LEFT JOIN users u ON u.id = e.assigned_to
		LEFT JOIN users a ON a.id = e.actor_id
		WHERE e.hotel_id = $1 AND e.order_id = $2
		ORDER BY e.created_at DESC, e.id
		LIMIT 500`, hotelID, orderID)
	if err != nil {
		return nil, wrap(err, "listando eventos")
	}
	defer rows.Close()
	out := []domain.OrderEvent{}
	for rows.Next() {
		var e domain.OrderEvent
		var from, to, assigned, assignedName, actor, comment sql.NullString
		if err := rows.Scan(&e.ID, &e.OrderID, &e.Kind, &from, &to, &assigned, &assignedName, &actor, &e.ActorName, &comment, &e.CreatedAt); err != nil {
			return nil, wrap(err, "leyendo eventos")
		}
		if from.Valid {
			s := domain.OrderStatus(from.String)
			e.FromStatus = &s
		}
		if to.Valid {
			s := domain.OrderStatus(to.String)
			e.ToStatus = &s
		}
		e.AssignedToID, e.AssignedToName, e.ActorID, e.Comment = strPtr(assigned), strPtr(assignedName), strPtr(actor), strPtr(comment)
		out = append(out, e)
	}
	return out, wrap(rows.Err(), "leyendo eventos")
}

func (r *orderRepository) Counts(ctx context.Context, hotelID, userID, applicantID string, dayStart, dayEnd time.Time) (domain.OrderCounts, error) {
	var c domain.OrderCounts
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE status = 'PENDING'),
		       count(*) FILTER (WHERE status = 'IN_PROGRESS'),
		       count(*) FILTER (WHERE status = 'RESOLVED' AND resolved_at >= $3 AND resolved_at < $4),
		       count(*) FILTER (WHERE assigned_to = $2 AND status IN ('PENDING', 'IN_PROGRESS')),
		       count(*) FILTER (WHERE priority = 'ALTA' AND status IN ('PENDING', 'IN_PROGRESS'))
		FROM orders
		WHERE hotel_id = $1 AND ($5 = '' OR applicant_id = $5)`,
		hotelID, userID, dayStart, dayEnd, applicantID).Scan(&c.Pending, &c.InProgress, &c.ResolvedToday, &c.AssignedToMe, &c.HighPriority)
	return c, wrap(err, "contando órdenes")
}
