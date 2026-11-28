package mock

import (
	"context"
	"strings"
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

	token := req.Token
	if token == "" {
		token = req.Endpoint
	}
	for i, sub := range r.subscriptions {
		subToken := sub.Token
		if subToken == "" {
			subToken = sub.Endpoint
		}
		if subToken == token {
			r.subscriptions[i] = req
			return nil
		}
	}
	r.subscriptions = append(r.subscriptions, req)
	return nil
}

func (r *notificationRepository) GetTokensByUserID(ctx context.Context, userID string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var tokens []string
	for _, sub := range r.subscriptions {
		if sub.UserID == userID {
			tok := sub.Token
			if tok == "" {
				tok = sub.Endpoint
			}
			if tok != "" {
				tokens = append(tokens, tok)
			}
		}
	}
	return tokens, nil
}

func (r *notificationRepository) GetTokensByUserName(ctx context.Context, userName string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var tokens []string
	for _, sub := range r.subscriptions {
		if strings.EqualFold(sub.UserName, userName) || strings.EqualFold(sub.UserID, userName) {
			tok := sub.Token
			if tok == "" {
				tok = sub.Endpoint
			}
			if tok != "" {
				tokens = append(tokens, tok)
			}
		}
	}
	return tokens, nil
}

func (r *notificationRepository) GetTokensByRoleOrGroup(ctx context.Context, roleOrGroup string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var tokens []string
	for _, sub := range r.subscriptions {
		if strings.EqualFold(sub.UserRole, roleOrGroup) || strings.EqualFold(sub.UserGroup, roleOrGroup) {
			tok := sub.Token
			if tok == "" {
				tok = sub.Endpoint
			}
			if tok != "" {
				tokens = append(tokens, tok)
			}
		}
	}
	return tokens, nil
}
