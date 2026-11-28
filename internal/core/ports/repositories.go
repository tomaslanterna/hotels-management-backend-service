package ports

import (
	"context"
	"hotels-management-backend-service/internal/core/domain"
)

type UserRepository interface {
	GetByUsername(ctx context.Context, username string) (*domain.User, error)
	GetByID(ctx context.Context, id string) (*domain.User, error)
	UpdateProfile(ctx context.Context, id string, name string, avatarURL string) (*domain.User, error)
	Create(ctx context.Context, req domain.CreateUserRequest) (*domain.User, error)
	UpdateUser(ctx context.Context, id string, req domain.CreateUserRequest) (*domain.User, error)
	DeleteUser(ctx context.Context, id string) error
	GetAll(ctx context.Context) ([]domain.User, error)
}

type FilterRepository interface {
	GetFilters(ctx context.Context) (*domain.FiltersResponse, error)
}

type OrderRepository interface {
	GetAll(ctx context.Context, params domain.OrderFilterParams) ([]domain.Order, error)
	GetByID(ctx context.Context, id string) (*domain.Order, error)
	Create(ctx context.Context, req domain.CreateOrderRequest) (*domain.Order, error)
	UpdateStatus(ctx context.Context, id string, status string, operatorName string) (*domain.Order, error)
	UpdateOrder(ctx context.Context, id string, req domain.UpdateOrderRequest) (*domain.Order, error)
}

type ReportRepository interface {
	GetSummary(ctx context.Context, timeframe string) (*domain.ReportSummary, error)
	GetRecurring(ctx context.Context, timeframe string) ([]domain.RecurringIncident, error)
	GetSectors(ctx context.Context, timeframe string) ([]domain.SectorDistribution, error)
}

type NotificationRepository interface {
	SaveSubscription(ctx context.Context, req domain.SubscribeNotificationRequest) error
	GetTokensByUserID(ctx context.Context, userID string) ([]string, error)
	GetTokensByUserName(ctx context.Context, userName string) ([]string, error)
	GetTokensByRoleOrGroup(ctx context.Context, roleOrGroup string) ([]string, error)
}
