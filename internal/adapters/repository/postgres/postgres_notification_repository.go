package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationRepository struct {
	db *sql.DB
}

func NewNotificationRepository(db *sql.DB) ports.NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) SaveSubscription(ctx context.Context, req domain.SubscribeNotificationRequest) error {
	token := req.Token
	if token == "" {
		token = req.Endpoint
	}
	if token == "" {
		token = "fcm-token-web-client-sigema"
	}
	deviceType := req.DeviceType
	if deviceType == "" {
		deviceType = "android"
	}

	// 1. Intentar actualizar si el token ya existe en la base de datos
	updateQuery := `UPDATE push_subscriptions 
		SET user_id = $1, user_name = $2, user_role = $3, user_group = $4, device_type = $5, created_at = CURRENT_TIMESTAMP
		WHERE token = $6;`
	res, err := r.db.ExecContext(ctx, updateQuery, req.UserID, req.UserName, req.UserRole, req.UserGroup, deviceType, token)
	if err == nil {
		if rows, rErr := res.RowsAffected(); rErr == nil && rows > 0 {
			return nil
		}
	}

	// 2. Si no existía, insertar nuevo registro
	insertQuery := `INSERT INTO push_subscriptions (token, user_id, user_name, user_role, user_group, device_type)
		VALUES ($1, $2, $3, $4, $5, $6);`
	_, err = r.db.ExecContext(ctx, insertQuery, token, req.UserID, req.UserName, req.UserRole, req.UserGroup, deviceType)
	if err != nil {
		return fmt.Errorf("error guardando suscripción push en PostgreSQL: %w", err)
	}
	return nil
}

func (r *notificationRepository) GetTokensByUserID(ctx context.Context, userID string) ([]string, error) {
	query := `SELECT token FROM push_subscriptions WHERE user_id = $1 AND token != '';`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil && t != "" {
			tokens = append(tokens, t)
		}
	}
	return tokens, nil
}

func (r *notificationRepository) GetTokensByUserName(ctx context.Context, userName string) ([]string, error) {
	query := `SELECT token FROM push_subscriptions WHERE LOWER(user_name) = LOWER($1) AND token != '';`
	rows, err := r.db.QueryContext(ctx, query, userName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil && t != "" {
			tokens = append(tokens, t)
		}
	}
	return tokens, nil
}

func (r *notificationRepository) GetTokensByRoleOrGroup(ctx context.Context, roleOrGroup string) ([]string, error) {
	query := `SELECT token FROM push_subscriptions WHERE (LOWER(user_role) = LOWER($1) OR LOWER(user_group) = LOWER($1)) AND token != '';`
	rows, err := r.db.QueryContext(ctx, query, roleOrGroup)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil && t != "" {
			tokens = append(tokens, t)
		}
	}
	return tokens, nil
}
