package mock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type orderRepository struct {
	mu        sync.RWMutex
	orders    []domain.Order
	nextIDVal int
}

func NewOrderRepository() ports.OrderRepository {
	opName := "Carlos Técnico"

	initialOrders := []domain.Order{
		{
			ID:            "2588",
			CreatedAt:     "2026-07-28T10:30:00Z",
			ApplicantName: "Juan Pérez (Gobernanta)",
			Priority:      "ALTA",
			Location:      "Habitación - 101",
			Status:        "PENDING",
			Description:   "Bordes de la puerta rozan al cerrar.",
			Observations:  "Requiere revisión urgente.",
			FailureType:   "Cerraduras y Accesos",
			PhotoBase64:   nil,
			OperatorName:  nil,
		},
		{
			ID:            "2589",
			CreatedAt:     "2026-07-28T14:15:00Z",
			ApplicantName: "María García (Maid)",
			Priority:      "MEDIA",
			Location:      "Piscina",
			Status:        "IN_PROGRESS",
			Description:   "Pérdida de agua cerca de la ducha de la piscina.",
			Observations:  "S/O.-",
			FailureType:   "Baño y Fontanería",
			PhotoBase64:   nil,
			OperatorName:  &opName,
		},
	}

	return &orderRepository{
		orders:    initialOrders,
		nextIDVal: 2590,
	}
}

func (r *orderRepository) GetAll(ctx context.Context, params domain.OrderFilterParams) ([]domain.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []domain.Order
	for _, order := range r.orders {
		if params.Status != "" && !strings.EqualFold(order.Status, params.Status) {
			continue
		}
		if params.Priority != "" && !strings.EqualFold(order.Priority, params.Priority) {
			continue
		}
		if params.Location != "" && !strings.Contains(strings.ToLower(order.Location), strings.ToLower(params.Location)) {
			continue
		}
		if params.FailureType != "" && !strings.EqualFold(order.FailureType, params.FailureType) {
			continue
		}
		result = append(result, order)
	}

	if result == nil {
		result = []domain.Order{}
	}

	return result, nil
}

func (r *orderRepository) GetByID(ctx context.Context, id string) (*domain.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, order := range r.orders {
		if order.ID == id {
			return &order, nil
		}
	}
	return nil, errors.New("orden no encontrada")
}

func (r *orderRepository) Create(ctx context.Context, req domain.CreateOrderRequest) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	newID := fmt.Sprintf("%d", r.nextIDVal)
	r.nextIDVal++

	status := req.Status
	if status == "" {
		status = "PENDING"
	}

	newOrder := domain.Order{
		ID:            newID,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		ApplicantName: req.ApplicantName,
		Priority:      req.Priority,
		Location:      req.Location,
		Status:        status,
		Description:   req.Description,
		Observations:  req.Observations,
		FailureType:   req.FailureType,
		PhotoBase64:   req.PhotoBase64,
		OperatorName:  req.OperatorName,
	}

	r.orders = append(r.orders, newOrder)
	return &newOrder, nil
}

func (r *orderRepository) UpdateStatus(ctx context.Context, id string, status string, operatorName string) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.orders {
		if r.orders[i].ID == id {
			r.orders[i].Status = status
			if operatorName != "" {
				op := operatorName
				r.orders[i].OperatorName = &op
			}
			return &r.orders[i], nil
		}
	}
	return nil, errors.New("orden no encontrada")
}

func (r *orderRepository) UpdateOrder(ctx context.Context, id string, req domain.UpdateOrderRequest) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.orders {
		if r.orders[i].ID == id {
			if req.ApplicantName != "" {
				r.orders[i].ApplicantName = req.ApplicantName
			}
			if req.Priority != "" {
				r.orders[i].Priority = req.Priority
			}
			if req.Location != "" {
				r.orders[i].Location = req.Location
			}
			if req.FailureType != "" {
				r.orders[i].FailureType = req.FailureType
			}
			if req.Description != "" {
				r.orders[i].Description = req.Description
			}
			if req.Observations != "" {
				r.orders[i].Observations = req.Observations
			}
			if req.Status != "" {
				r.orders[i].Status = req.Status
			}
			if req.OperatorName != nil {
				r.orders[i].OperatorName = req.OperatorName
			}
			return &r.orders[i], nil
		}
	}
	return nil, errors.New("orden no encontrada")
}
