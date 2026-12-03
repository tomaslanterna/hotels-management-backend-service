package domain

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
