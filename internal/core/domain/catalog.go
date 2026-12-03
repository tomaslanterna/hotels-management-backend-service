package domain

import "strings"

// CatalogKind son los catálogos simples por hotel (nombre + orden + activo).
type CatalogKind string

const (
	CatalogSector      CatalogKind = "SECTOR"
	CatalogFailureType CatalogKind = "FAILURE_TYPE"
)

type CatalogItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Active   bool   `json:"active"`
}

type CatalogItemRequest struct {
	Name     *string `json:"name"`
	Position *int    `json:"position"`
	Active   *bool   `json:"active"`
}

func (r *CatalogItemRequest) Validate(creating bool) error {
	if r.Name != nil {
		n := strings.TrimSpace(*r.Name)
		r.Name = &n
	}
	if (creating && r.Name == nil) || (r.Name != nil && (*r.Name == "" || len(*r.Name) > 120)) {
		return FieldError("name", "el nombre es obligatorio (hasta 120 caracteres)")
	}
	return nil
}

// Estados y prioridades de las órdenes: constantes del dominio (con CHECK en la tabla).
type OrderStatus string

const (
	StatusPending    OrderStatus = "PENDING"
	StatusInProgress OrderStatus = "IN_PROGRESS"
	StatusResolved   OrderStatus = "RESOLVED"
	StatusRejected   OrderStatus = "REJECTED"
)

var OrderStatuses = []Option{
	{Value: string(StatusPending), Label: "Pendiente"},
	{Value: string(StatusInProgress), Label: "En Proceso"},
	{Value: string(StatusResolved), Label: "Resuelta"},
	{Value: string(StatusRejected), Label: "Rechazada"},
}

func (s OrderStatus) Valid() bool {
	switch s {
	case StatusPending, StatusInProgress, StatusResolved, StatusRejected:
		return true
	}
	return false
}

// Open: la orden todavía requiere trabajo.
func (s OrderStatus) Open() bool { return s == StatusPending || s == StatusInProgress }

type Priority string

const (
	PriorityHigh   Priority = "ALTA"
	PriorityMedium Priority = "MEDIA"
	PriorityLow    Priority = "BAJA"
)

var OrderPriorities = []Option{
	{Value: string(PriorityHigh), Label: "Alta"},
	{Value: string(PriorityMedium), Label: "Media"},
	{Value: string(PriorityLow), Label: "Baja"},
}

// ParsePriority acepta también los valores en inglés que mandaban versiones viejas.
func ParsePriority(s string) (Priority, bool) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "ALTA", "HIGH":
		return PriorityHigh, true
	case "MEDIA", "MEDIUM":
		return PriorityMedium, true
	case "BAJA", "LOW":
		return PriorityLow, true
	}
	return "", false
}
