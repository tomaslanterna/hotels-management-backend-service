package domain

type NotificationKeys struct {
	P256dh string `json:"p256dh,omitempty"`
	Auth   string `json:"auth,omitempty"`
}

type PushNotificationPayload struct {
	Title  string            `json:"title"`
	Body   string            `json:"body"`
	Data   map[string]string `json:"data,omitempty"`
	Tokens []string          `json:"tokens"`
}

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
