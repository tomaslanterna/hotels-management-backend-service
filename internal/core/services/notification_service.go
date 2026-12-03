package services

import (
	"context"
	"log/slog"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationService struct {
	repo   ports.NotificationRepository
	users  ports.UserRepository
	sender ports.PushSender
}

// NewNotificationService: sender puede ser nil (modo simulación: solo log).
func NewNotificationService(repo ports.NotificationRepository, users ports.UserRepository, sender ports.PushSender) ports.NotificationService {
	return &notificationService{repo: repo, users: users, sender: sender}
}

func (s *notificationService) Subscribe(ctx context.Context, p domain.Principal, req domain.SubscribeNotificationRequest) (*domain.GenericResponse, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		token = strings.TrimSpace(req.Endpoint)
	}
	if token == "" || len(token) > 4096 {
		return nil, domain.FieldError("token", "el token o endpoint de suscripción es obligatorio")
	}
	creds, err := s.users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	device := strings.TrimSpace(req.DeviceType)
	if device == "" {
		device = "web"
	}
	if err := s.repo.SaveSubscription(ctx, domain.PushSubscription{
		HotelID: p.HotelID, Token: token, UserID: p.UserID, UserName: creds.Name, UserRole: p.Role, DeviceType: device,
	}); err != nil {
		// sin el token: identifica un dispositivo y no hace falta para diagnosticar
		slog.ErrorContext(ctx, "no se pudo guardar la suscripción push", "user_id", p.UserID, "hotel_id", p.HotelID, "role", p.Role, "device", device, "error", err)
		return nil, err
	}
	slog.InfoContext(ctx, "suscripción push registrada", "user_id", p.UserID, "hotel_id", p.HotelID, "role", p.Role, "device", device)
	return &domain.GenericResponse{Status: "success", Message: "Suscripción a notificaciones registrada exitosamente"}, nil
}

// NotifyOrderCreated avisa al técnico asignado o, si no hay, a los técnicos del hotel.
func (s *notificationService) NotifyOrderCreated(ctx context.Context, hotelID string, o domain.Order) error {
	var tokens []string
	var err error
	if o.AssignedToID != nil {
		tokens, err = s.repo.TokensForUsers(ctx, hotelID, []string{*o.AssignedToID})
	}
	if err == nil && len(tokens) == 0 {
		tokens, err = s.repo.TokensForRoles(ctx, hotelID, []domain.Role{domain.RoleTechnician})
	}
	if err != nil {
		return err
	}
	return s.dispatch(ctx, hotelID, "🛠️ Nueva orden #"+itoa(o.Number)+": "+o.Location,
		"Prioridad "+string(o.Priority)+" · "+truncate(o.Description, 120),
		map[string]string{"orderId": o.ID, "type": "NEW_ORDER", "priority": string(o.Priority)}, tokens)
}

func (s *notificationService) NotifyOrderAssigned(ctx context.Context, hotelID string, o domain.Order) error {
	if o.AssignedToID == nil {
		return nil
	}
	tokens, err := s.repo.TokensForUsers(ctx, hotelID, []string{*o.AssignedToID})
	if err != nil {
		return err
	}
	return s.dispatch(ctx, hotelID, "📋 Te asignaron la orden #"+itoa(o.Number),
		o.Location+" · "+truncate(o.Description, 120),
		map[string]string{"orderId": o.ID, "type": "ORDER_ASSIGNED"}, tokens)
}

func (s *notificationService) NotifyOrderResolved(ctx context.Context, hotelID string, o domain.Order) error {
	if o.ApplicantID == nil {
		return nil
	}
	tokens, err := s.repo.TokensForUsers(ctx, hotelID, []string{*o.ApplicantID})
	if err != nil {
		return err
	}
	who := "El equipo de mantenimiento"
	if o.OperatorName != nil && *o.OperatorName != "" {
		who = *o.OperatorName
	}
	return s.dispatch(ctx, hotelID, "✅ Orden #"+itoa(o.Number)+" resuelta", who+" completó la reparación en "+o.Location+".",
		map[string]string{"orderId": o.ID, "type": "ORDER_RESOLVED", "status": string(domain.StatusResolved)}, tokens)
}

func (s *notificationService) dispatch(ctx context.Context, hotelID, title, body string, data map[string]string, tokens []string) error {
	if len(tokens) == 0 {
		slog.InfoContext(ctx, "push sin dispositivos registrados", "hotel_id", hotelID, "type", data["type"], "order_id", data["orderId"])
		return nil
	}
	if s.sender == nil {
		slog.InfoContext(ctx, "push en modo simulación", "hotel_id", hotelID, "devices", len(tokens), "type", data["type"])
		return nil
	}
	return s.sender.Send(ctx, domain.PushMessage{Title: title, Body: body, Data: data, Tokens: tokens})
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
