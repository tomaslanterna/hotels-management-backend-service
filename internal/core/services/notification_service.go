package services

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationService struct {
	repo   ports.NotificationRepository
	users  ports.UserRepository
	sender ports.PushSender
	clock  func() time.Time
}

// NewNotificationService: sender puede ser nil (modo simulación: solo log).
func NewNotificationService(repo ports.NotificationRepository, users ports.UserRepository, sender ports.PushSender) ports.NotificationService {
	return &notificationService{repo: repo, users: users, sender: sender, clock: time.Now}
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
	// Si se cargó ya asignada a otro, también le queda en la campanita.
	if o.AssignedToID != nil && (o.ApplicantID == nil || *o.AssignedToID != *o.ApplicantID) {
		if err := s.inbox(ctx, hotelID, *o.AssignedToID, domain.InboxOrderAssigned, o,
			"Te asignaron la orden #"+itoa(o.Number), o.Location+" · "+truncate(o.Description, 120)); err != nil {
			return err
		}
	}
	return s.dispatch(ctx, hotelID, "🛠️ Nueva orden #"+itoa(o.Number)+": "+o.Location,
		"Prioridad "+string(o.Priority)+" · "+truncate(o.Description, 120),
		map[string]string{"orderId": o.ID, "type": "NEW_ORDER", "priority": string(o.Priority)}, tokens)
}

// NotifyOrderAssigned avisa al técnico asignado (campanita y push), salvo que
// se la haya tomado él mismo.
func (s *notificationService) NotifyOrderAssigned(ctx context.Context, hotelID, actorID string, o domain.Order) error {
	if o.AssignedToID == nil || *o.AssignedToID == actorID {
		return nil
	}
	title := "Te asignaron la orden #" + itoa(o.Number)
	body := o.Location + " · " + truncate(o.Description, 120)
	if err := s.inbox(ctx, hotelID, *o.AssignedToID, domain.InboxOrderAssigned, o, title, body); err != nil {
		return err
	}
	tokens, err := s.repo.TokensForUsers(ctx, hotelID, []string{*o.AssignedToID})
	if err != nil {
		return err
	}
	return s.dispatch(ctx, hotelID, "📋 "+title, body,
		map[string]string{"orderId": o.ID, "type": "ORDER_ASSIGNED"}, tokens)
}

// NotifyOrderResolved avisa a quien cargó la orden (campanita y push), salvo
// que la haya resuelto él mismo.
func (s *notificationService) NotifyOrderResolved(ctx context.Context, hotelID, actorID string, o domain.Order) error {
	if o.ApplicantID == nil || *o.ApplicantID == actorID {
		return nil
	}
	who := "El equipo de mantenimiento"
	if o.OperatorName != nil && *o.OperatorName != "" {
		who = *o.OperatorName
	}
	title := "Orden #" + itoa(o.Number) + " resuelta"
	body := who + " completó la reparación en " + o.Location + "."
	if err := s.inbox(ctx, hotelID, *o.ApplicantID, domain.InboxOrderResolved, o, title, body); err != nil {
		return err
	}
	tokens, err := s.repo.TokensForUsers(ctx, hotelID, []string{*o.ApplicantID})
	if err != nil {
		return err
	}
	return s.dispatch(ctx, hotelID, "✅ "+title, body,
		map[string]string{"orderId": o.ID, "type": "ORDER_RESOLVED", "status": string(domain.StatusResolved)}, tokens)
}

// NotifyKenfixBlocksToday avisa a los ADMIN y TECHNICIAN activos del hotel
// (campanita y push) qué habitaciones se bloquean hoy.
func (s *notificationService) NotifyKenfixBlocksToday(ctx context.Context, hotelID string, rooms []int, releaseTime string) error {
	if len(rooms) == 0 {
		return nil
	}
	nums := make([]string, len(rooms))
	for i, r := range rooms {
		nums[i] = itoa(r)
	}
	title := "Se bloquea hoy la " + nums[0]
	if len(rooms) > 1 {
		title = "Se bloquean hoy " + itoa(len(rooms)) + " habitaciones"
	}
	body := strings.Join(nums, ", ") + " · se liberan a las " + releaseTime
	roles := []domain.Role{domain.RoleAdmin, domain.RoleTechnician}
	users, err := s.users.ListInHotel(ctx, hotelID, roles, true, domain.PageQuery{Limit: 500})
	if err != nil {
		return err
	}
	now := s.clock().UTC()
	items := make([]domain.NewInboxNotification, 0, len(users.Items))
	for _, u := range users.Items {
		items = append(items, domain.NewInboxNotification{
			HotelID: hotelID, UserID: u.ID, Type: domain.InboxKenfixBlocksToday,
			Title: truncate(title, 200), Body: truncate(body, 500), CreatedAt: now,
		})
	}
	if len(items) > 0 {
		if err := s.repo.AddInbox(ctx, items); err != nil {
			return err
		}
	}
	tokens, err := s.repo.TokensForRoles(ctx, hotelID, roles)
	if err != nil {
		return err
	}
	return s.dispatch(ctx, hotelID, "🛏️ "+title, body, map[string]string{"type": "KENFIX_BLOCKS_TODAY", "url": "/kenfix/bloqueos"}, tokens)
}

func (s *notificationService) inbox(ctx context.Context, hotelID, userID string, t domain.InboxType, o domain.Order, title, body string) error {
	id := o.ID
	return s.repo.AddInbox(ctx, []domain.NewInboxNotification{{
		HotelID: hotelID, UserID: userID, Type: t, OrderID: &id,
		Title: truncate(title, 200), Body: truncate(body, 500), CreatedAt: s.clock().UTC(),
	}})
}

func (s *notificationService) Inbox(ctx context.Context, p domain.Principal) (*domain.Inbox, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	items, err := s.repo.ListInbox(ctx, p.HotelID, p.UserID, domain.InboxLimit)
	if err != nil {
		return nil, err
	}
	unread, err := s.repo.UnreadCount(ctx, p.HotelID, p.UserID)
	if err != nil {
		return nil, err
	}
	return &domain.Inbox{Items: items, UnreadCount: unread}, nil
}

func (s *notificationService) MarkRead(ctx context.Context, p domain.Principal, req domain.MarkNotificationsReadRequest) (*domain.UnreadCount, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	if len(req.IDs) > domain.InboxLimit {
		return nil, domain.FieldError("ids", "demasiados avisos en un solo pedido")
	}
	ids := make([]string, 0, len(req.IDs))
	for _, id := range req.IDs {
		if _, err := uuid.Parse(id); err != nil {
			return nil, domain.FieldError("ids", "id de aviso inválido")
		}
		ids = append(ids, id)
	}
	if err := s.repo.MarkRead(ctx, p.HotelID, p.UserID, ids, s.clock().UTC()); err != nil {
		return nil, err
	}
	unread, err := s.repo.UnreadCount(ctx, p.HotelID, p.UserID)
	if err != nil {
		return nil, err
	}
	return &domain.UnreadCount{UnreadCount: unread}, nil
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
