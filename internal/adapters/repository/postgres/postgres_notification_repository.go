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
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (token, hotel_id, user_id, user_name, user_role, user_group, device_type)
		VALUES ($1, $2, $3, $4, $5, $5, $6)
		ON CONFLICT (token) DO UPDATE
		SET hotel_id = EXCLUDED.hotel_id, user_id = EXCLUDED.user_id, user_name = EXCLUDED.user_name,
		    user_role = EXCLUDED.user_role, user_group = EXCLUDED.user_group,
		    device_type = EXCLUDED.device_type, created_at = now()`,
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
