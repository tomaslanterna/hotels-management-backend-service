package ports

import (
	"context"
	"hotels-management-backend-service/internal/core/domain"
)

// Los métodos que trabajan sobre datos de un hotel reciben hotelID y lo usan en el
// WHERE. Las únicas búsquedas sin hotel son las del login y la validación del token
// (todavía no se sabe de qué hotel es el usuario).

type UserRepository interface {
	// FindForLogin busca por usuario sin distinguir mayúsculas (todos los hoteles).
	FindForLogin(ctx context.Context, username string) (*domain.UserCredentials, error)
	// GetByID busca en todos los hoteles: solo para autenticar y para el propio perfil.
	GetByID(ctx context.Context, id string) (*domain.UserCredentials, error)
	GetInHotel(ctx context.Context, hotelID, id string) (*domain.User, error)
	// ListInHotel ordena por nombre; roles vacío = todos.
	ListInHotel(ctx context.Context, hotelID string, roles []domain.Role, activeOnly bool, q domain.PageQuery) (domain.Page[domain.User], error)
	// FindByNameInHotel busca usuarios activos con ese nombre exacto (sin mayúsculas).
	FindByNameInHotel(ctx context.Context, hotelID, name string) ([]domain.User, error)
	Create(ctx context.Context, u domain.NewUser) (*domain.User, error)
	Update(ctx context.Context, hotelID, id string, p domain.UserPatch) (*domain.User, error)
	// UpdateSelf modifica el propio usuario (perfil y contraseña), sin importar el hotel.
	UpdateSelf(ctx context.Context, id string, p domain.UserPatch) (*domain.User, error)
}

type HotelRepository interface {
	List(ctx context.Context, q domain.PageQuery) (domain.Page[domain.Hotel], error)
	GetByID(ctx context.Context, id string) (*domain.Hotel, error)
	// Create crea el hotel y sus catálogos por defecto en una sola transacción.
	Create(ctx context.Context, req domain.CreateHotelRequest) (*domain.Hotel, error)
	Update(ctx context.Context, id string, req domain.UpdateHotelRequest) (*domain.Hotel, error)
}

type CatalogRepository interface {
	List(ctx context.Context, kind domain.CatalogKind, hotelID string, includeInactive bool) ([]domain.CatalogItem, error)
	GetByID(ctx context.Context, kind domain.CatalogKind, hotelID, id string) (*domain.CatalogItem, error)
	// FindByName busca sin distinguir mayúsculas (activos e inactivos).
	FindByName(ctx context.Context, kind domain.CatalogKind, hotelID, name string) (*domain.CatalogItem, error)
	Create(ctx context.Context, kind domain.CatalogKind, hotelID string, req domain.CatalogItemRequest) (*domain.CatalogItem, error)
	Update(ctx context.Context, kind domain.CatalogKind, hotelID, id string, req domain.CatalogItemRequest) (*domain.CatalogItem, error)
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
