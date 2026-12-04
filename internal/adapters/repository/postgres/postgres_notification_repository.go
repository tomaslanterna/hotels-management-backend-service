package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationRepository struct {
	db *sql.DB
}

func NewNotificationRepository(db *sql.DB) ports.NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) SaveSubscription(ctx context.Context, s domain.PushSubscription) error {
	// UPDATE y después INSERT en vez de ON CONFLICT (token): en producción la
	// tabla puede venir de un CREATE TABLE IF NOT EXISTS anterior sin UNIQUE
	// en token, y ahí ON CONFLICT falla.
	res, err := r.db.ExecContext(ctx, `
		UPDATE push_subscriptions
		SET hotel_id = $2, user_id = $3, user_name = $4, user_role = $5, user_group = $5,
		    device_type = $6, created_at = now()
		WHERE token = $1`,
		s.Token, s.HotelID, s.UserID, s.UserName, string(s.UserRole), s.DeviceType)
	if err != nil {
		return wrap(err, "actualizando suscripción push")
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		return nil
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (token, hotel_id, user_id, user_name, user_role, user_group, device_type)
		VALUES ($1, $2, $3, $4, $5, $5, $6)`,
		s.Token, s.HotelID, s.UserID, s.UserName, string(s.UserRole), s.DeviceType)
	return wrap(err, "guardando suscripción push")
}

// Los tokens se cruzan con users para que solo reciban avisos usuarios activos
// del mismo hotel (aunque la suscripción haya quedado de otro hotel o rol).
func (r *notificationRepository) TokensForUsers(ctx context.Context, hotelID string, userIDs []string) ([]string, error) {
	return r.tokens(ctx, `
		SELECT p.token FROM push_subscriptions p
		JOIN users u ON u.id = p.user_id
		WHERE p.hotel_id = $1 AND u.hotel_id = $1 AND u.active AND u.id = ANY($2) AND p.token <> ''
		LIMIT 500`, hotelID, pq.Array(userIDs))
}

func (r *notificationRepository) TokensForRoles(ctx context.Context, hotelID string, roles []domain.Role) ([]string, error) {
	rs := make([]string, len(roles))
	for i, x := range roles {
		rs[i] = string(x)
	}
	return r.tokens(ctx, `
		SELECT p.token FROM push_subscriptions p
		JOIN users u ON u.id = p.user_id
		WHERE p.hotel_id = $1 AND u.hotel_id = $1 AND u.active AND u.role = ANY($2) AND p.token <> ''
		LIMIT 500`, hotelID, pq.Array(rs))
}

func (r *notificationRepository) tokens(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "buscando tokens push")
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, wrap(err, "leyendo tokens push")
		}
		out = append(out, t)
	}
	return out, wrap(rows.Err(), "leyendo tokens push")
}

// ── Avisos dentro de la app ─────────────────────────────────────────────────

// AddInbox inserta solo para usuarios activos del hotel: el JOIN con users
// descarta a quien se desactivó o es de otro hotel.
func (r *notificationRepository) AddInbox(ctx context.Context, items []domain.NewInboxNotification) error {
	for _, n := range items {
		_, err := r.db.ExecContext(ctx, `
			INSERT INTO notifications (hotel_id, user_id, type, order_id, title, body, created_at)
			SELECT $1, u.id, $3, $4, $5, $6, $7
			FROM users u
			WHERE u.id = $2 AND u.hotel_id = $1 AND u.active`,
			n.HotelID, n.UserID, string(n.Type), n.OrderID, n.Title, n.Body, n.CreatedAt)
		if err != nil {
			return wrap(err, "guardando aviso")
		}
	}
	return nil
}

func (r *notificationRepository) ListInbox(ctx context.Context, hotelID, userID string, limit int) ([]domain.InboxNotification, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, type, order_id, title, body, created_at, read_at
		FROM notifications
		WHERE hotel_id = $1 AND user_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3`, hotelID, userID, limit)
	if err != nil {
		return nil, wrap(err, "listando avisos")
	}
	defer rows.Close()
	out := []domain.InboxNotification{}
	for rows.Next() {
		var n domain.InboxNotification
		var t string
		var orderID sql.NullString
		var readAt sql.NullTime
		if err := rows.Scan(&n.ID, &t, &orderID, &n.Title, &n.Body, &n.CreatedAt, &readAt); err != nil {
			return nil, wrap(err, "leyendo aviso")
		}
		n.Type = domain.InboxType(t)
		if orderID.Valid {
			n.OrderID = &orderID.String
		}
		if readAt.Valid {
			at := readAt.Time
			n.ReadAt = &at
		}
		out = append(out, n)
	}
	return out, wrap(rows.Err(), "listando avisos")
}

func (r *notificationRepository) UnreadCount(ctx context.Context, hotelID, userID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*) FROM notifications
		WHERE hotel_id = $1 AND user_id = $2 AND read_at IS NULL`, hotelID, userID).Scan(&n)
	return n, wrap(err, "contando avisos sin leer")
}

func (r *notificationRepository) MarkRead(ctx context.Context, hotelID, userID string, ids []string, at time.Time) error {
	q := `UPDATE notifications SET read_at = $3
		WHERE hotel_id = $1 AND user_id = $2 AND read_at IS NULL`
	args := []any{hotelID, userID, at}
	if len(ids) > 0 {
		q += ` AND id = ANY($4::uuid[])`
		args = append(args, pq.Array(ids))
	}
	_, err := r.db.ExecContext(ctx, q, args...)
	return wrap(err, "marcando avisos como leídos")
}
