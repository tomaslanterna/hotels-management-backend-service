package ports

import (
	"context"
	"time"

	"hotels-management-backend-service/internal/core/domain"
)

// Los services reciben el Principal (quién pide y sobre qué hotel) y validan
// rol, hotel y datos. Devuelven errores de domain (domain.Error).

type AuthService interface {
	Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error)
	// Authenticate valida el token y confirma el usuario contra la base.
	// hotelOverride es el header X-Hotel-Id (solo lo puede usar un SUPERADMIN).
	Authenticate(ctx context.Context, token, hotelOverride string) (domain.Principal, error)
	Me(ctx context.Context, p domain.Principal) (*domain.MeResponse, error)
	ChangePassword(ctx context.Context, p domain.Principal, req domain.ChangePasswordRequest) (*domain.LoginResponse, error)
	UpdateProfile(ctx context.Context, p domain.Principal, req domain.UpdateProfileRequest) (*domain.User, error)
}

type UserService interface {
	List(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.User], error)
	ListTechnicians(ctx context.Context, p domain.Principal) ([]domain.UserRef, error)
	Create(ctx context.Context, p domain.Principal, req domain.CreateUserRequest) (*domain.User, error)
	Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateUserRequest) (*domain.User, error)
	Deactivate(ctx context.Context, p domain.Principal, id string) error
}

type HotelService interface {
	List(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.Hotel], error)
	Create(ctx context.Context, p domain.Principal, req domain.CreateHotelRequest) (*domain.Hotel, error)
	Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateHotelRequest) (*domain.Hotel, error)
}

type CatalogService interface {
	Filters(ctx context.Context, p domain.Principal) (*domain.FiltersResponse, error)
	List(ctx context.Context, p domain.Principal, kind domain.CatalogKind, includeInactive bool) ([]domain.CatalogItem, error)
	Create(ctx context.Context, p domain.Principal, kind domain.CatalogKind, req domain.CatalogItemRequest) (*domain.CatalogItem, error)
	Update(ctx context.Context, p domain.Principal, kind domain.CatalogKind, id string, req domain.CatalogItemRequest) (*domain.CatalogItem, error)
}

type OrderService interface {
	List(ctx context.Context, p domain.Principal, f domain.OrderFilter, q domain.PageQuery) (domain.Page[domain.Order], error)
	Get(ctx context.Context, p domain.Principal, id string) (*domain.Order, error)
	Create(ctx context.Context, p domain.Principal, req domain.CreateOrderRequest) (*domain.Order, error)
	UpdateStatus(ctx context.Context, p domain.Principal, id string, req domain.UpdateOrderStatusRequest) (*domain.Order, error)
	Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateOrderRequest) (*domain.Order, error)
	Events(ctx context.Context, p domain.Principal, id string) ([]domain.OrderEvent, error)
	AddPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error)
}

type ReportService interface {
	GetSummary(ctx context.Context, p domain.Principal, q domain.ReportQuery) (*domain.ReportSummary, error)
	GetRecurring(ctx context.Context, p domain.Principal, q domain.ReportQuery) ([]domain.RecurringIncident, error)
	GetSectors(ctx context.Context, p domain.Principal, q domain.ReportQuery) ([]domain.SectorDistribution, error)
	// GetKPIs: indicadores del período con la comparación y la serie.
	GetKPIs(ctx context.Context, p domain.Principal, q domain.ReportQuery) (*domain.KPIReport, error)
	// ExportReport devuelve las órdenes filtradas y la zona horaria del hotel (para el CSV).
	ExportReport(ctx context.Context, p domain.Principal, req domain.ExportReportRequest) ([]domain.Order, *time.Location, error)
}

type NotificationService interface {
	Subscribe(ctx context.Context, p domain.Principal, req domain.SubscribeNotificationRequest) (*domain.GenericResponse, error)
	// Inbox: avisos de la campanita del usuario y cuántos no leyó.
	Inbox(ctx context.Context, p domain.Principal) (*domain.Inbox, error)
	MarkRead(ctx context.Context, p domain.Principal, req domain.MarkNotificationsReadRequest) (*domain.UnreadCount, error)

	NotifyOrderCreated(ctx context.Context, hotelID string, o domain.Order) error
	// actorID es quien hizo el cambio: no se le avisa a sí mismo.
	NotifyOrderAssigned(ctx context.Context, hotelID, actorID string, o domain.Order) error
	NotifyOrderResolved(ctx context.Context, hotelID, actorID string, o domain.Order) error
	// NotifyKenfixBlocksToday avisa (campanita y push) a ADMIN y TECHNICIAN qué
	// habitaciones se bloquean hoy.
	NotifyKenfixBlocksToday(ctx context.Context, hotelID string, rooms []int, releaseTime string) error
}

type ControlService interface {
	Templates(ctx context.Context, p domain.Principal, t string, includeInactive bool) ([]domain.ControlTemplate, error)
	Standards(ctx context.Context, p domain.Principal) ([]domain.Standard, error)
	UpdateItem(ctx context.Context, p domain.Principal, id string, req domain.UpdateControlItemRequest) (*domain.ControlTemplateItem, error)
	ListRuns(ctx context.Context, p domain.Principal, t, from, to string, withValues bool, q domain.PageQuery) (domain.Page[domain.ControlRun], error)
	LatestRun(ctx context.Context, p domain.Principal, t string) (*domain.ControlRun, error)
	GetRun(ctx context.Context, p domain.Principal, id string) (*domain.ControlRun, error)
	// CreateRun devuelve created=false si el control ya existía (reintento).
	CreateRun(ctx context.Context, p domain.Principal, req domain.CreateControlRunRequest) (*domain.ControlRun, bool, error)
	AddRunPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error)

	ListEquipment(ctx context.Context, p domain.Principal, includeInactive bool) ([]domain.Equipment, error)
	CreateEquipment(ctx context.Context, p domain.Principal, req domain.EquipmentRequest) (*domain.Equipment, error)
	UpdateEquipment(ctx context.Context, p domain.Principal, id string, req domain.EquipmentRequest) (*domain.Equipment, error)
}

type ConsumptionService interface {
	Meters(ctx context.Context, p domain.Principal, includeInactive bool) ([]domain.Meter, error)
	List(ctx context.Context, p domain.Principal, from, to string) ([]domain.ConsumptionReading, error)
	Latest(ctx context.Context, p domain.Principal) (*domain.ConsumptionReading, error)
	Get(ctx context.Context, p domain.Principal, id string) (*domain.ConsumptionReading, error)
	// Create devuelve created=false si la lectura ya existía (reintento).
	Create(ctx context.Context, p domain.Principal, req domain.CreateConsumptionReadingRequest) (*domain.ConsumptionReading, bool, error)
}

type LogbookService interface {
	List(ctx context.Context, p domain.Principal, f LogbookQuery, q domain.PageQuery) (domain.Page[domain.LogbookEntry], error)
	Get(ctx context.Context, p domain.Principal, id string) (*domain.LogbookEntry, error)
	// Create devuelve created=false si la novedad ya existía (reintento).
	Create(ctx context.Context, p domain.Principal, req domain.CreateLogbookEntryRequest) (*domain.LogbookEntry, bool, error)
	Resolve(ctx context.Context, p domain.Principal, id string, req domain.ResolveLogbookEntryRequest) (*domain.LogbookEntry, error)
	AddPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error)
}

// LogbookQuery son los filtros tal como llegan en la query (?sector=&sectorId=&pending=&from=&to=).
type LogbookQuery struct {
	Sector, SectorID, From, To string
	Pending                    *bool
}

type HomeService interface {
	Today(ctx context.Context, p domain.Principal) (*domain.HomeToday, error)
}

type KenfixService interface {
	Plan(ctx context.Context, p domain.Principal) (*domain.KenfixPlan, error)
	UpdateSettings(ctx context.Context, p domain.Principal, req domain.KenfixSettingsRequest) (*domain.KenfixSettings, error)

	AddRooms(ctx context.Context, p domain.Principal, req domain.KenfixRoomsRequest) (*domain.KenfixBulkResult, error)
	UpdateRoom(ctx context.Context, p domain.Principal, number int, req domain.KenfixRoomPatch) (*domain.KenfixRoom, error)
	SetFrequencies(ctx context.Context, p domain.Principal, req domain.KenfixFrequenciesRequest) (*domain.KenfixBulkResult, error)
	SetUsage(ctx context.Context, p domain.Principal, req domain.KenfixUsageRequest) (*domain.KenfixBulkResult, error)

	RoomReviews(ctx context.Context, p domain.Principal, number int) ([]domain.KenfixReview, error)
	// Reviews: revisiones del hotel entre from y to (fechas de revisión), con
	// los datos calculados, sin fotos. Paginado del más nuevo al más viejo.
	Reviews(ctx context.Context, p domain.Principal, from, to string, q domain.PageQuery) (domain.Page[domain.KenfixReview], error)
	// CreateReview devuelve created=false si ya existía (reintento).
	CreateReview(ctx context.Context, p domain.Principal, req domain.KenfixReviewRequest) (*domain.KenfixReview, bool, error)
	UpdateReview(ctx context.Context, p domain.Principal, id string, req domain.KenfixReviewPatch) (*domain.KenfixReview, error)
	DeleteReview(ctx context.Context, p domain.Principal, id string) error
	AddReviewPhoto(ctx context.Context, p domain.Principal, id string, data []byte) (*domain.Attachment, error)

	// Blocks: status OPEN (por defecto) o CLOSED (cerrados desde since, por defecto 30 días).
	Blocks(ctx context.Context, p domain.Principal, status, since string) ([]domain.KenfixBlock, error)
	UpdateBlock(ctx context.Context, p domain.Principal, id string, req domain.KenfixBlockPatch) (*domain.KenfixBlock, error)
	// BlockOp: domain.BlockOpDone, BlockOpCancel o BlockOpReopen.
	BlockOp(ctx context.Context, p domain.Principal, id, op string) (*domain.KenfixBlock, error)
	ApplyBlockDates(ctx context.Context, p domain.Principal, req domain.KenfixBlockDatesRequest) (*domain.KenfixBlockDatesResult, error)
	MarkBlocksExported(ctx context.Context, p domain.Principal) (*domain.KenfixExportMark, error)

	TodayVacancy(ctx context.Context, p domain.Principal) (*domain.KenfixVacancyList, error)
	SaveTodayVacancy(ctx context.Context, p domain.Principal, req domain.KenfixVacancyRequest) (*domain.KenfixVacancyResult, error)

	Audit(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.KenfixAuditEntry], error)
	Import(ctx context.Context, p domain.Principal, req domain.KenfixImportRequest, dryRun bool) (*domain.KenfixImportResult, error)

	// NotifyToday (ADMIN) manda ya el aviso de hoy del hotel, si hay bloqueos y no salió.
	NotifyToday(ctx context.Context, p domain.Principal) (*domain.KenfixNotifyResult, error)
	// RunDailyNotifications es el job: recorre los hoteles activos y manda el
	// aviso de los que están en horario (de las 7 hasta la hora de liberación).
	RunDailyNotifications(ctx context.Context) ([]domain.KenfixNotifyResult, error)
	// Home: el resumen para Inicio (nil si el hotel no cargó habitaciones).
	Home(ctx context.Context, hotel domain.Hotel) (*domain.HomeKenfix, error)
}
