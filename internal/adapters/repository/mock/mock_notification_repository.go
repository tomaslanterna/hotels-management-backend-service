package mock

import (
	"context"
	"sync"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationRepository struct {
	mu            sync.Mutex
	subscriptions []domain.SubscribeNotificationRequest
}

func NewNotificationRepository() ports.NotificationRepository {
	return &notificationRepository{
		subscriptions: make([]domain.SubscribeNotificationRequest, 0),
	}
}

func (r *notificationRepository) SaveSubscription(ctx context.Context, req domain.SubscribeNotificationRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.subscriptions = append(r.subscriptions, req)
	return nil
}
