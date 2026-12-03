package postgres

import (
	"context"
	"database/sql"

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
