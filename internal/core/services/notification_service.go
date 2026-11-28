package services

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationService struct {
	notificationRepo ports.NotificationRepository
	fcmClient        *messaging.Client
}

func NewNotificationService(notificationRepo ports.NotificationRepository) ports.NotificationService {
	s := &notificationService{
		notificationRepo: notificationRepo,
	}

	// Inicialización de Firebase Admin SDK
	ctx := context.Background()
	var opts []option.ClientOption

	credFile := os.Getenv("FIREBASE_CREDENTIALS_FILE")
	if credFile == "" {
		candidates := []string{
			"sigema-app-firebase-adminsdk-fbsvc-26868e797a.json",
			"firebase-service-account.json",
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				credFile = c
				break
			}
		}
		if credFile == "" {
			matches, _ := filepath.Glob("*firebase*.json")
			if len(matches) > 0 {
				credFile = matches[0]
			}
		}
	}

	credJSON := os.Getenv("FIREBASE_CREDENTIALS_JSON")

	if credJSON != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(credJSON)))
		log.Println("🔥 [FIREBASE] Cargando credenciales desde variable FIREBASE_CREDENTIALS_JSON")
	} else if credFile != "" {
		opts = append(opts, option.WithCredentialsFile(credFile))
		log.Printf("🔥 [FIREBASE] Cargando credenciales desde archivo: %s", credFile)
	}

	if len(opts) > 0 {
		app, err := firebase.NewApp(ctx, nil, opts...)
		if err != nil {
			log.Printf("⚠️ [FIREBASE] Error inicializando Firebase App: %v", err)
		} else {
			client, err := app.Messaging(ctx)
			if err != nil {
				log.Printf("⚠️ [FIREBASE] Error obteniendo cliente FCM: %v", err)
			} else {
				s.fcmClient = client
				log.Println("🔥 [FIREBASE] Cliente FCM inicializado y listo para enviar notificaciones Push!")
			}
		}
	} else {
		log.Println("ℹ️ [FIREBASE] Sin credenciales configuradas (FIREBASE_CREDENTIALS_FILE o firebase-service-account.json). Las notificaciones se despacharán en modo simulación (log).")
	}

	return s
}

func (s *notificationService) Subscribe(ctx context.Context, req domain.SubscribeNotificationRequest) (*domain.GenericResponse, error) {
	if req.Token == "" && req.Endpoint == "" {
		return nil, errors.New("el token o endpoint de suscripción es requerido")
	}

	err := s.notificationRepo.SaveSubscription(ctx, req)
	if err != nil {
		log.Printf("❌ [PUSH SUBSCRIBE ERROR] Falló guardar suscripción en DB: %v (User: %s, Role: %s)", err, req.UserName, req.UserRole)
		return nil, err
	}

	log.Printf("✅ [PUSH SUBSCRIBE SUCCESS] Suscripción registrada para usuario '%s' (ID: %s, Rol: %s, Dispositivo: %s)", req.UserName, req.UserID, req.UserRole, req.DeviceType)
	return &domain.GenericResponse{
		Status:  "success",
		Message: "Suscripción a notificaciones registrada exitosamente",
	}, nil
}

func (s *notificationService) NotifyNewOrder(ctx context.Context, order domain.Order) error {
	var tokens []string

	// 1. Si la orden tiene un operador asignado, buscar sus tokens
	if order.OperatorName != nil && *order.OperatorName != "" {
		tks, err := s.notificationRepo.GetTokensByUserName(ctx, *order.OperatorName)
		if err == nil && len(tks) > 0 {
			tokens = append(tokens, tks...)
		}
	}

	// 2. Si no tiene operador asignado o no tiene tokens registrados, notificar al grupo de técnicos
	if len(tokens) == 0 {
		tks, err := s.notificationRepo.GetTokensByRoleOrGroup(ctx, "TECHNICIAN")
		if err == nil {
			tokens = append(tokens, tks...)
		}
	}

	if len(tokens) == 0 {
		opName := "Sin asignar"
	if order.OperatorName != nil && *order.OperatorName != "" {
		opName = *order.OperatorName
	}
	log.Printf("ℹ️ [NOTIFICACIONES] No hay tokens registrados para la orden %s (Operador: %s)", order.ID, opName)
		return nil
	}

	title := "🛠️ Nueva Incidencia: " + order.Location
	body := "Prioridad: " + order.Priority + " - " + order.Description
	data := map[string]string{
		"orderId":  order.ID,
		"type":     "NEW_ORDER",
		"location": order.Location,
		"priority": order.Priority,
	}

	return s.dispatchPush(ctx, title, body, data, tokens)
}

func (s *notificationService) NotifyOrderResolved(ctx context.Context, order domain.Order) error {
	if order.ApplicantName == "" {
		return nil
	}

	tokens, err := s.notificationRepo.GetTokensByUserName(ctx, order.ApplicantName)
	if err != nil || len(tokens) == 0 {
		log.Printf("ℹ️ [NOTIFICACIONES] No hay tokens registrados para el solicitante '%s' de la orden %s", order.ApplicantName, order.ID)
		return nil
	}

	operator := "El equipo de mantenimiento"
	if order.OperatorName != nil && *order.OperatorName != "" {
		operator = *order.OperatorName
	}

	title := "✅ Incidencia Resuelta: " + order.Location
	body := operator + " completó la reparación en " + order.Location + "."
	data := map[string]string{
		"orderId": order.ID,
		"type":    "ORDER_RESOLVED",
		"status":  "RESOLVED",
	}

	return s.dispatchPush(ctx, title, body, data, tokens)
}

func (s *notificationService) dispatchPush(ctx context.Context, title string, body string, data map[string]string, tokens []string) error {
	log.Printf("🔔 [PUSH DISPATCH] Enviando notificación a %d dispositivo(s): '%s' - '%s'", len(tokens), title, body)

	if s.fcmClient == nil {
		log.Println("ℹ️ [PUSH DISPATCH] Modo simulación activo. Mensaje registrado.")
		return nil
	}

	msg := &messaging.MulticastMessage{
		Tokens: tokens,
		Notification: &messaging.Notification{
			Title: title,
			Body:  body,
		},
		Data: data,
		Android: &messaging.AndroidConfig{
			Priority: "high",
			Notification: &messaging.AndroidNotification{
				Sound:       "default",
				ClickAction: "OPEN_ORDER_DETAIL",
			},
		},
	}

	resp, err := s.fcmClient.SendEachForMulticast(ctx, msg)
	if err != nil {
		log.Printf("❌ [FIREBASE FCM] Error enviando mensaje multicast: %v", err)
		return err
	}

	log.Printf("✅ [FIREBASE FCM] Enviado con éxito: %d mensajes entregados, %d fallidos", resp.SuccessCount, resp.FailureCount)
	return nil
}
