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
	endpoint := req.Endpoint
	if endpoint == "" {
		endpoint = "fcm-token-web-client-sigema"
	}
	query := `INSERT INTO push_subscriptions (token, device_type) VALUES ($1, $2);`
	_, err := r.db.ExecContext(ctx, query, endpoint, "web")
	if err != nil {
		return fmt.Errorf("error guardando suscripción push en PostgreSQL: %w", err)
	}
	return nil
}
