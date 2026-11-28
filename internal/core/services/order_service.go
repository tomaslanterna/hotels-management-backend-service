package services

import (
	"context"
	"errors"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type orderService struct {
	orderRepo           ports.OrderRepository
	notificationService ports.NotificationService
}

func NewOrderService(orderRepo ports.OrderRepository, notificationService ports.NotificationService) ports.OrderService {
	return &orderService{
		orderRepo:           orderRepo,
		notificationService: notificationService,
	}
}

func (s *orderService) GetOrders(ctx context.Context, params domain.OrderFilterParams) ([]domain.Order, error) {
	return s.orderRepo.GetAll(ctx, params)
}

func (s *orderService) GetOrderByID(ctx context.Context, id string) (*domain.Order, error) {
	if id == "" {
		return nil, errors.New("debe proporcionar un ID de orden válido")
	}
	return s.orderRepo.GetByID(ctx, id)
}

func (s *orderService) CreateOrder(ctx context.Context, req domain.CreateOrderRequest) (*domain.CreateOrderResponse, error) {
	if req.ApplicantName == "" {
		return nil, errors.New("el nombre del solicitante es requerido")
	}
	if req.Description == "" {
		return nil, errors.New("la descripción de la incidencia es requerida")
	}
	if req.Location == "" {
		return nil, errors.New("la ubicación es requerida")
	}
	if req.Status == "" {
		req.Status = "PENDING"
	}

	order, err := s.orderRepo.Create(ctx, req)
	if err != nil {
		return nil, err
	}

	// Disparo asíncrono de notificación Push a técnico o grupo
	if s.notificationService != nil && order != nil {
		go func(createdOrder domain.Order) {
			_ = s.notificationService.NotifyNewOrder(context.Background(), createdOrder)
		}(*order)
	}

	return &domain.CreateOrderResponse{
		Status:  "success",
		ID:      order.ID,
		Message: "Orden de servicio creada correctamente",
	}, nil
}

func (s *orderService) UpdateOrderStatus(ctx context.Context, id string, req domain.UpdateOrderStatusRequest) (*domain.GenericResponse, error) {
	if id == "" {
		return nil, errors.New("ID de orden no proporcionado")
	}
	if req.Status == "" {
		return nil, errors.New("el nuevo estado es requerido")
	}

	updatedOrder, err := s.orderRepo.UpdateStatus(ctx, id, req.Status, req.OperatorName)
	if err != nil {
		return nil, err
	}

	// Disparo asíncrono de notificación Push al solicitante cuando se resuelve la orden
	if req.Status == "RESOLVED" && s.notificationService != nil && updatedOrder != nil {
		go func(resolvedOrder domain.Order) {
			_ = s.notificationService.NotifyOrderResolved(context.Background(), resolvedOrder)
		}(*updatedOrder)
	}

	return &domain.GenericResponse{
		Status:  "success",
		Message: "Estado de orden actualizado correctamente",
	}, nil
}

func (s *orderService) UpdateOrder(ctx context.Context, id string, req domain.UpdateOrderRequest) (*domain.Order, error) {
	if id == "" {
		return nil, errors.New("ID de orden no proporcionado")
	}
	return s.orderRepo.UpdateOrder(ctx, id, req)
}
