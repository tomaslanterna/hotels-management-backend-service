package domain

import "time"

type NotificationKeys struct {
	P256dh string `json:"p256dh,omitempty"`
	Auth   string `json:"auth,omitempty"`
}

// SubscribeNotificationRequest registra un dispositivo. El usuario, su rol y su
// hotel salen del token: userId/userName/userRole/userGroup del body se ignoran
// (se aceptan para no romper al front).
type SubscribeNotificationRequest struct {
	Token      string           `json:"token"`
	Endpoint   string           `json:"endpoint,omitempty"`
	Keys       NotificationKeys `json:"keys,omitempty"`
	UserID     string           `json:"userId,omitempty"`
	UserName   string           `json:"userName,omitempty"`
	UserRole   string           `json:"userRole,omitempty"`
	UserGroup  string           `json:"userGroup,omitempty"`
	DeviceType string           `json:"deviceType,omitempty"`
}

// PushSubscription es lo que se guarda.
type PushSubscription struct {
	HotelID    string
	Token      string
	UserID     string
	UserName   string
	UserRole   Role
	DeviceType string
}

// PushMessage es un aviso para uno o más dispositivos.
type PushMessage struct {
	Title  string
	Body   string
	Data   map[string]string
	Tokens []string
}

// ── Avisos dentro de la app ─────────────────────────────────────────────────

type InboxType string

const (
	InboxOrderResolved InboxType = "ORDER_RESOLVED"
	InboxOrderAssigned InboxType = "ORDER_ASSIGNED"
	// InboxKenfixBlocksToday: Ken-Fix, habitaciones que se bloquean hoy (sin orden).
	InboxKenfixBlocksToday InboxType = "KENFIX_BLOCKS_TODAY"
)

// InboxLimit: cuántos avisos devuelve la lista (los más nuevos).
const InboxLimit = 50

// InboxNotification es un aviso de la campanita.
type InboxNotification struct {
	ID        string     `json:"id"`
	Type      InboxType  `json:"type"`
	OrderID   *string    `json:"orderId"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt"`
}

// NewInboxNotification es lo que se guarda al resolver o asignar una orden.
type NewInboxNotification struct {
	HotelID   string
	UserID    string
	Type      InboxType
	OrderID   *string
	Title     string
	Body      string
	CreatedAt time.Time
}

// Inbox es la respuesta de GET /notifications.
type Inbox struct {
	Items       []InboxNotification `json:"items"`
	UnreadCount int                 `json:"unreadCount"`
}

// MarkNotificationsReadRequest: ids vacío marca todas como leídas.
type MarkNotificationsReadRequest struct {
	IDs []string `json:"ids"`
}

// UnreadCount es la respuesta de POST /notifications/read.
type UnreadCount struct {
	UnreadCount int `json:"unreadCount"`
}
