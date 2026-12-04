package domain

import (
	"strings"
	"time"
)

// Order es una orden de servicio. Location, ApplicantName y OperatorName se
// mantienen como texto para no romper al front; los datos nuevos son SectorID,
// PlaceDetail, FailureTypeID, ApplicantID y AssignedToID.
type Order struct {
	ID            string       `json:"id"`
	Number        int          `json:"number"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     *time.Time   `json:"updatedAt"`
	ResolvedAt    *time.Time   `json:"resolvedAt"`
	Status        OrderStatus  `json:"status"`
	Priority      Priority     `json:"priority"`
	SectorID      *string      `json:"sectorId"`
	Sector        string       `json:"sector"`
	PlaceDetail   *string      `json:"placeDetail"`
	Location      string       `json:"location"`
	FailureTypeID *string      `json:"failureTypeId"`
	FailureType   string       `json:"failureType"`
	Description   string       `json:"description"`
	Observations  string       `json:"observations"`
	ApplicantID   *string      `json:"applicantId"`
	ApplicantName string       `json:"applicantName"`
	AssignedToID  *string      `json:"assignedToId"`
	OperatorName  *string      `json:"operatorName"`
	PhotoBase64   *string      `json:"photoBase64"` // solo órdenes anteriores a Storage
	Photos        []Attachment `json:"photos"`
	// RoomOutOfService: la habitación queda bloqueada (no se puede vender)
	// desde que se crea la orden hasta que se resuelve. Se usa en los reportes.
	RoomOutOfService bool `json:"roomOutOfService"`
}

// BuildLocation arma el texto "Sector - detalle" que usa el front.
func BuildLocation(sector string, detail *string) string {
	if detail != nil && strings.TrimSpace(*detail) != "" {
		return sector + " - " + strings.TrimSpace(*detail)
	}
	return sector
}

// ParseLocation separa "Habitación - 101" en sector y detalle.
func ParseLocation(location string) (sector string, detail *string) {
	s, d, found := strings.Cut(location, " - ")
	sector = strings.TrimSpace(s)
	if found {
		if d = strings.TrimSpace(d); d != "" {
			detail = &d
		}
	}
	return sector, detail
}

type OrderFilter struct {
	Status        string
	Priority      string
	Location      string // nombre del sector (o texto de la ubicación en órdenes viejas)
	SectorID      string
	FailureType   string
	FailureTypeID string
	AssignedTo    string // id de usuario ("me" se resuelve en el service)
	ApplicantID   string // un APPLICANT solo ve las suyas
	From, To      *time.Time
}

type CreateOrderRequest struct {
	ApplicantName string  `json:"applicantName"`
	Priority      string  `json:"priority"`
	Location      string  `json:"location"`
	SectorID      *string `json:"sectorId"`
	PlaceDetail   *string `json:"placeDetail"`
	FailureType   string  `json:"failureType"`
	FailureTypeID *string `json:"failureTypeId"`
	Description   string  `json:"description"`
	Observations  string  `json:"observations"`
	PhotoBase64   *string `json:"photoBase64"`
	OperatorName  *string `json:"operatorName"`
	AssignedToID  *string `json:"assignedToId"`
	Status        string  `json:"status,omitempty"`
	// RoomOutOfService solo lo puede marcar mantenimiento.
	RoomOutOfService bool `json:"roomOutOfService"`
}

type CreateOrderResponse struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Number  int    `json:"number"`
	Message string `json:"message"`
	Order   *Order `json:"order"`
}

type UpdateOrderStatusRequest struct {
	Status       string  `json:"status"`
	OperatorName string  `json:"operatorName"`
	AssignedToID *string `json:"assignedToId"`
	Comment      string  `json:"comment"`
}

// UpdateOrderRequest: los campos vacíos no se modifican. OperatorName "" (no
// null) o AssignedToID "" sacan la asignación.
type UpdateOrderRequest struct {
	ApplicantName string  `json:"applicantName,omitempty"`
	Priority      string  `json:"priority,omitempty"`
	Location      string  `json:"location,omitempty"`
	SectorID      *string `json:"sectorId,omitempty"`
	PlaceDetail   *string `json:"placeDetail,omitempty"`
	FailureType   string  `json:"failureType,omitempty"`
	FailureTypeID *string `json:"failureTypeId,omitempty"`
	Description   string  `json:"description,omitempty"`
	Observations  string  `json:"observations,omitempty"`
	Status        string  `json:"status,omitempty"`
	OperatorName  *string `json:"operatorName,omitempty"`
	AssignedToID  *string `json:"assignedToId,omitempty"`
	PhotoBase64   *string `json:"photoBase64,omitempty"`
	// RoomOutOfService: nil = no cambia. Solo mantenimiento.
	RoomOutOfService *bool `json:"roomOutOfService,omitempty"`
}

// NewOrder es lo que se guarda al crear una orden (el número lo asigna el repositorio).
type NewOrder struct {
	ID            string
	HotelID       string
	CreatedAt     time.Time
	Status        OrderStatus
	Priority      Priority
	SectorID      *string
	PlaceDetail   *string
	Location      string
	FailureTypeID *string
	FailureType   string
	Description   string
	Observations  string
	ApplicantID   *string
	ApplicantName string
	AssignedToID  *string
	OperatorName  *string
	PhotoBase64   *string
	ActorID       string
	ActorName     string
	// RoomOutOfService: la habitación queda bloqueada hasta que se resuelva.
	RoomOutOfService bool
}

// OrderPatch: nil = no cambia. ClearAssignment saca el técnico.
type OrderPatch struct {
	Status          *OrderStatus
	Priority        *Priority
	SectorID        *string
	PlaceDetail     *string
	ClearPlace      bool
	Location        *string
	FailureTypeID   *string
	FailureType     *string
	Description     *string
	Observations    *string
	ApplicantName   *string
	AssignedToID    *string
	OperatorName    *string
	ClearAssignment bool
	ResolvedAt      *time.Time
	ClearResolvedAt bool
	PhotoBase64     *string // solo si Storage no está configurado (compatibilidad)
	// RoomOutOfService: nil = no cambia.
	RoomOutOfService *bool
	UpdatedAt        time.Time
}

type OrderEventKind string

const (
	EventCreated       OrderEventKind = "CREATED"
	EventStatusChanged OrderEventKind = "STATUS_CHANGED"
	EventAssigned      OrderEventKind = "ASSIGNED"
	EventEdited        OrderEventKind = "EDITED"
	EventComment       OrderEventKind = "COMMENT"
)

type OrderEvent struct {
	ID             string         `json:"id"`
	OrderID        string         `json:"orderId"`
	Kind           OrderEventKind `json:"kind"`
	FromStatus     *OrderStatus   `json:"fromStatus"`
	ToStatus       *OrderStatus   `json:"toStatus"`
	AssignedToID   *string        `json:"assignedToId"`
	AssignedToName *string        `json:"assignedToName"`
	ActorID        *string        `json:"actorId"`
	ActorName      string         `json:"actorName"`
	Comment        *string        `json:"comment"`
	CreatedAt      time.Time      `json:"createdAt"`
}

type NewOrderEvent struct {
	Kind         OrderEventKind
	FromStatus   *OrderStatus
	ToStatus     *OrderStatus
	AssignedToID *string
	ActorID      string
	ActorName    string
	Comment      *string
	CreatedAt    time.Time
}

// OrderCounts son los contadores de la pantalla de Inicio.
type OrderCounts struct {
	Pending       int `json:"pending"`
	InProgress    int `json:"inProgress"`
	ResolvedToday int `json:"resolvedToday"`
	AssignedToMe  int `json:"assignedToMe"`
	HighPriority  int `json:"highPriorityOpen"`
}
