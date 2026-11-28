package ports

import (
	"context"
	"hotels-management-backend-service/internal/core/domain"
)

type AuthService interface {
	Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error)
	GetAuthenticatedUser(ctx context.Context, userID string) (*domain.User, error)
	UpdateProfile(ctx context.Context, userID string, req domain.UpdateProfileRequest) (*domain.GenericResponse, error)
	CreateUser(ctx context.Context, req domain.CreateUserRequest) (*domain.CreateUserResponse, error)
	UpdateUser(ctx context.Context, id string, req domain.CreateUserRequest) (*domain.User, error)
	DeleteUser(ctx context.Context, id string) error
	GetUsers(ctx context.Context) ([]domain.User, error)
}

type FilterService interface {
	GetFilters(ctx context.Context) (*domain.FiltersResponse, error)
}

type OrderService interface {
	GetOrders(ctx context.Context, params domain.OrderFilterParams) ([]domain.Order, error)
	GetOrderByID(ctx context.Context, id string) (*domain.Order, error)
	CreateOrder(ctx context.Context, req domain.CreateOrderRequest) (*domain.CreateOrderResponse, error)
	UpdateOrderStatus(ctx context.Context, id string, req domain.UpdateOrderStatusRequest) (*domain.GenericResponse, error)
	UpdateOrder(ctx context.Context, id string, req domain.UpdateOrderRequest) (*domain.Order, error)
}

type ReportService interface {
	GetSummary(ctx context.Context, timeframe string) (*domain.ReportSummary, error)
	GetRecurring(ctx context.Context, timeframe string) ([]domain.RecurringIncident, error)
	GetSectors(ctx context.Context, timeframe string) ([]domain.SectorDistribution, error)
	ExportReport(ctx context.Context, req domain.ExportReportRequest) ([]domain.Order, error)
}

type NotificationService interface {
	Subscribe(ctx context.Context, req domain.SubscribeNotificationRequest) (*domain.GenericResponse, error)
	NotifyNewOrder(ctx context.Context, order domain.Order) error
	NotifyOrderResolved(ctx context.Context, order domain.Order) error
}
