package mock

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type filterRepository struct{}

func NewFilterRepository() ports.FilterRepository {
	return &filterRepository{}
}

func (r *filterRepository) GetFilters(ctx context.Context) (*domain.FiltersResponse, error) {
	return &domain.FiltersResponse{
		StatusOptions: []domain.Option{
			{Value: "PENDING", Label: "Pendiente"},
			{Value: "IN_PROGRESS", Label: "En Proceso"},
			{Value: "RESOLVED", Label: "Resuelta"},
			{Value: "REJECTED", Label: "Rechazada"},
		},
		PriorityOptions: []domain.Option{
			{Value: "ALTA", Label: "Alta"},
			{Value: "MEDIA", Label: "Media"},
			{Value: "BAJA", Label: "Baja"},
		},
		LocationOptions: []domain.Option{
			{Value: "Cocina", Label: "Cocina"},
			{Value: "Habitación", Label: "Habitación"},
			{Value: "Piscina", Label: "Piscina"},
			{Value: "Gimnasio", Label: "Gimnasio"},
			{Value: "Restaurant", Label: "Restaurant"},
			{Value: "Bar", Label: "Bar"},
			{Value: "Recepción", Label: "Recepción"},
			{Value: "Sala de eventos", Label: "Sala de eventos"},
			{Value: "Generador", Label: "Generador"},
			{Value: "Azotea", Label: "Azotea"},
			{Value: "Sala de calderas", Label: "Sala de calderas"},
			{Value: "Sala de bombas", Label: "Sala de bombas"},
		},
		FailureTypeOptions: []domain.Option{
			{Value: "Baño y Fontanería", Label: "Baño y Fontanería"},
			{Value: "Aire Acondicionado y Clima", Label: "Aire Acondicionado y Clima"},
			{Value: "Iluminación y Electricidad", Label: "Iluminación y Electricidad"},
			{Value: "Cama y Mobiliario", Label: "Cama y Mobiliario"},
			{Value: "Cerraduras y Accesos", Label: "Cerraduras y Accesos"},
			{Value: "TV y Entretenimiento", Label: "TV y Entretenimiento"},
			{Value: "General / Estructural", Label: "General / Estructural"},
		},
	}, nil
}
