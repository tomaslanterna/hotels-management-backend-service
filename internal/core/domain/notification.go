package domain

type NotificationKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type SubscribeNotificationRequest struct {
	Endpoint string           `json:"endpoint"`
	Keys     NotificationKeys `json:"keys"`
}
