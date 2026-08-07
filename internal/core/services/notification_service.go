package services

import (
	"context"
	"errors"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type notificationService struct {
	notificationRepo ports.NotificationRepository
}

func NewNotificationService(notificationRepo ports.NotificationRepository) ports.NotificationService {
	return &notificationService{
		notificationRepo: notificationRepo,
	}
}

func (s *notificationService) Subscribe(ctx context.Context, req domain.SubscribeNotificationRequest) (*domain.GenericResponse, error) {
	if req.Endpoint == "" {
		return nil, errors.New("el endpoint de suscripción es requerido")
	}

	err := s.notificationRepo.SaveSubscription(ctx, req)
	if err != nil {
		return nil, err
	}

	return &domain.GenericResponse{
		Status:  "success",
		Message: "Suscripción a notificaciones registrada",
	}, nil
}
