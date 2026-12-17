package ports

import (
	"context"
	"hotels-management-backend-service/internal/core/domain"
	"time"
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
	List(ctx context.Context, hotelID string, f domain.OrderFilter, q domain.PageQuery) (domain.Page[domain.Order], error)
	Get(ctx context.Context, hotelID, id string) (*domain.Order, error)
	// Create toma el número siguiente del contador del hotel, inserta la orden y
	// el evento CREATED en una sola transacción.
	Create(ctx context.Context, o domain.NewOrder) (*domain.Order, error)
	// Update bloquea la orden, llama a change con el estado actual y guarda el
	// cambio y sus eventos en una sola transacción. Si change devuelve un patch
	// nil, no se guarda nada.
	Update(ctx context.Context, hotelID, id string, change func(current domain.Order) (*domain.OrderPatch, []domain.NewOrderEvent, error)) (*domain.Order, error)
	ListEvents(ctx context.Context, hotelID, orderID string) ([]domain.OrderEvent, error)
	// Counts cuenta órdenes para Inicio (applicantID no vacío = solo las de ese usuario).
	Counts(ctx context.Context, hotelID, userID, applicantID string, dayStart, dayEnd time.Time) (domain.OrderCounts, error)
}

type AttachmentRepository interface {
	Create(ctx context.Context, a domain.StoredAttachment) error
	ListByOwners(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerIDs []string) ([]domain.StoredAttachment, error)
	CountByOwner(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerID string) (int, error)
}

// ReportRepository agrega las órdenes del hotel creadas en el período.
type ReportRepository interface {
	Stats(ctx context.Context, hotelID string, r domain.TimeRange) (domain.OrderStats, error)
	// ByFailureType ordena de la más frecuente a la menos.
	ByFailureType(ctx context.Context, hotelID string, r domain.TimeRange, limit int) ([]domain.FailureTypeStat, error)
	// BySector ordena del sector con más órdenes al que menos.
	BySector(ctx context.Context, hotelID string, r domain.TimeRange) ([]domain.SectorStat, error)
	// OrderFacts: las órdenes del hotel (sin las rechazadas) creadas en
	// [from, to) más las creadas antes que seguían abiertas en from, hasta limit.
	OrderFacts(ctx context.Context, hotelID string, from, to time.Time, limit int) ([]domain.OrderFact, error)
}

type NotificationRepository interface {
	SaveSubscription(ctx context.Context, sub domain.PushSubscription) error
	// TokensForUsers: dispositivos de esos usuarios, solo si son del hotel y están activos.
	TokensForUsers(ctx context.Context, hotelID string, userIDs []string) ([]string, error)
	// TokensForRoles: dispositivos de los usuarios activos del hotel con esos roles.
	TokensForRoles(ctx context.Context, hotelID string, roles []domain.Role) ([]string, error)

	// AddInbox guarda avisos de la campanita (solo para usuarios activos del hotel).
	AddInbox(ctx context.Context, items []domain.NewInboxNotification) error
	// ListInbox: los avisos más nuevos del usuario en el hotel, hasta limit.
	ListInbox(ctx context.Context, hotelID, userID string, limit int) ([]domain.InboxNotification, error)
	UnreadCount(ctx context.Context, hotelID, userID string) (int, error)
	// MarkRead marca como leídos esos ids del usuario (todos si ids está vacío).
	MarkRead(ctx context.Context, hotelID, userID string, ids []string, at time.Time) error
}

type EquipmentRepository interface {
	List(ctx context.Context, hotelID string, includeInactive bool) ([]domain.Equipment, error)
	Get(ctx context.Context, hotelID, id string) (*domain.Equipment, error)
	Create(ctx context.Context, hotelID string, req domain.EquipmentRequest) (*domain.Equipment, error)
	Update(ctx context.Context, hotelID, id string, req domain.EquipmentRequest) (*domain.Equipment, error)
}

type ControlRepository interface {
	// ListTemplates devuelve las plantillas con sus ítems (t vacío = todos los tipos).
	ListTemplates(ctx context.Context, hotelID string, t domain.ControlType, includeInactive bool) ([]domain.ControlTemplate, error)
	// GetTemplate incluye los ítems inactivos.
	GetTemplate(ctx context.Context, hotelID, id string) (*domain.ControlTemplate, error)
	// UpdateItem bloquea el ítem, llama a change y, si devuelve un ítem, lo guarda
	// y sube la versión de la plantilla en la misma transacción.
	UpdateItem(ctx context.Context, hotelID, id string, change func(cur domain.ControlTemplateItem) (*domain.ControlTemplateItem, error)) (*domain.ControlTemplateItem, error)
	// CreateRun es idempotente por id: si ya existe en el hotel devuelve
	// created=false; si el id es de otro hotel, Conflict.
	CreateRun(ctx context.Context, run domain.NewControlRun) (created bool, err error)
	// GetRun incluye los valores.
	GetRun(ctx context.Context, hotelID, id string) (*domain.ControlRun, error)
	// ListRuns devuelve resúmenes, del más nuevo al más viejo. Con
	// f.WithValues trae también los valores (nunca las fotos).
	ListRuns(ctx context.Context, hotelID string, f domain.ControlRunFilter, q domain.PageQuery) (domain.Page[domain.ControlRun], error)
	// LatestRun devuelve nil si no hay ninguno (con valores).
	LatestRun(ctx context.Context, hotelID string, t domain.ControlType) (*domain.ControlRun, error)
}

type ConsumptionRepository interface {
	Meters(ctx context.Context, hotelID string, includeInactive bool) ([]domain.Meter, error)
	// Get, Latest y List devuelven cada lectura con la siguiente de cada medidor
	// (MeterReading.Next) para calcular el consumo.
	Get(ctx context.Context, hotelID, id string) (*domain.ConsumptionReading, error)
	// Latest devuelve nil si todavía no hay lecturas.
	Latest(ctx context.Context, hotelID string) (*domain.ConsumptionReading, error)
	// List devuelve las lecturas entre from y to (inclusive), de la más nueva a la más vieja.
	List(ctx context.Context, hotelID string, from, to domain.Date) ([]domain.ConsumptionReading, error)
	// Create guarda la lectura del día. Con el hotel bloqueado, llama a check con
	// la lectura anterior y la siguiente de cada medidor. Es idempotente por id
	// (created=false si ya existía en el hotel; Conflict si es de otro hotel o si
	// ya hay otra lectura para esa fecha).
	Create(ctx context.Context, r domain.NewConsumptionReading, check func(prev, next map[string]domain.MeterNeighbor) error) (created bool, err error)
}

type LogbookRepository interface {
	// List ordena de la más nueva a la más vieja (occurred_at, id).
	List(ctx context.Context, hotelID string, f domain.LogbookFilter, q domain.PageQuery) (domain.Page[domain.LogbookEntry], error)
	Get(ctx context.Context, hotelID, id string) (*domain.LogbookEntry, error)
	// Create es idempotente por id (created=false si ya existía en el hotel;
	// Conflict si el id es de otro hotel).
	Create(ctx context.Context, e domain.NewLogbookEntry) (created bool, err error)
	// Resolve cierra una novedad pendiente (Conflict NOT_PENDING si no lo está).
	Resolve(ctx context.Context, hotelID, id, userID string, at time.Time, note *string) error
	CountPending(ctx context.Context, hotelID string) (int, error)
}

// KenfixRepository: Ken-Fix (revisión preventiva de habitaciones). Todo por hotel.
type KenfixRepository interface {
	// Settings devuelve la configuración del hotel (la por defecto si todavía no tiene).
	Settings(ctx context.Context, hotelID string) (domain.KenfixSettings, error)
	SaveSettings(ctx context.Context, hotelID string, s domain.KenfixSettings, userID string, at time.Time) error
	// MarkBlockExport guarda la hora del PDF para recepción y devuelve la anterior.
	MarkBlockExport(ctx context.Context, hotelID string, at time.Time) (*time.Time, error)
	// ClaimDailyPush anota que el aviso de hoy ya salió. Devuelve false si ya estaba anotado.
	ClaimDailyPush(ctx context.Context, hotelID string, day domain.Date) (bool, error)

	// Rooms ordena por número.
	Rooms(ctx context.Context, hotelID string) ([]domain.KenfixRoom, error)
	// AddRooms agrega los números que faltan (1×, en servicio) y devuelve cuántos agregó.
	AddRooms(ctx context.Context, hotelID string, numbers []int) (int, error)
	UpdateRoom(ctx context.Context, hotelID string, number int, p domain.KenfixRoomPatch) (*domain.KenfixRoom, error)
	// SetFrequencies pone la frecuencia de cada número; el resto del hotel queda en 1×.
	SetFrequencies(ctx context.Context, hotelID string, byNumber map[int]int) error
	// SetUsage guarda las noches de uso de esos números (los demás no cambian).
	SetUsage(ctx context.Context, hotelID string, byNumber map[int]int) error

	// Reviews: las revisiones (sin fotos) de una habitación o, con roomID vacío,
	// de todo el hotel, de la más nueva a la más vieja. Hasta 20 000.
	Reviews(ctx context.Context, hotelID, roomID string) ([]domain.KenfixReview, error)
	Review(ctx context.Context, hotelID, id string) (*domain.KenfixReview, error)
	// SaveReview crea (create=true, idempotente por id) o edita la revisión y, en
	// la misma transacción, con el bloqueo abierto de la habitación bloqueado,
	// aplica lo que decide decide. created=false si ya existía (reintento): en
	// ese caso no se toca nada. Conflict ID_TAKEN si el id es de otro hotel.
	SaveReview(ctx context.Context, row domain.KenfixReviewRow, create bool,
		decide func(open *domain.KenfixBlock) (domain.KenfixBlockChange, error)) (created bool, err error)
	// DeleteReview borra la revisión (y anula el bloqueo abierto que abrió).
	DeleteReview(ctx context.Context, hotelID, id, actorID string, at time.Time) error

	// Blocks: status BlockOpen (abiertos) o BlocksClosed (hechos y anulados con
	// closed_at desde closedSince), hasta limit. Abiertos por prioridad y antigüedad;
	// cerrados del más reciente al más viejo.
	Blocks(ctx context.Context, hotelID string, status domain.KenfixBlockStatus, closedSince *time.Time, limit int) ([]domain.KenfixBlock, error)
	Block(ctx context.Context, hotelID, id string) (*domain.KenfixBlock, error)
	// UpdateBlock bloquea el bloqueo, llama a change y guarda lo que devuelve.
	// Conflict si al reabrir la habitación ya tiene otro abierto.
	UpdateBlock(ctx context.Context, hotelID, id string, change func(cur domain.KenfixBlock) (domain.KenfixBlock, error)) (*domain.KenfixBlock, error)

	// Vacancy devuelve la lista de libres de ese día, o nil.
	Vacancy(ctx context.Context, hotelID string, day domain.Date) (*domain.KenfixVacancyList, error)
	// SaveVacancy reemplaza la lista del día.
	SaveVacancy(ctx context.Context, hotelID string, l domain.KenfixVacancyList) error

	AddAudit(ctx context.Context, a domain.NewKenfixAudit) error
	// Audit: del más nuevo al más viejo.
	Audit(ctx context.Context, hotelID string, q domain.PageQuery) (domain.Page[domain.KenfixAuditEntry], error)
}
