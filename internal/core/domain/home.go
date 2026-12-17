package domain

import "time"

// HomeToday es la pantalla de Inicio. Un APPLICANT solo recibe sus órdenes
// (routines, consumption, alerts y logbook vienen en null).
type HomeToday struct {
	Date        Date             `json:"date"`
	Hotel       HotelSummary     `json:"hotel"`
	Routines    *HomeRoutines    `json:"routines"`
	Consumption *HomeConsumption `json:"consumption"`
	Alerts      *HomeAlerts      `json:"alerts"`
	Orders      OrderCounts      `json:"orders"`
	Logbook     *HomeLogbook     `json:"logbook"`
	// Kenfix: resumen de la revisión de habitaciones (null para APPLICANT o si el hotel no cargó habitaciones).
	Kenfix *HomeKenfix `json:"kenfix"`
}

// HomeRoutines: «Rutinas de hoy x de y». Se espera un control por cada turno
// de cada plantilla activa (expectedShifts).
type HomeRoutines struct {
	Done     int             `json:"done"`
	Expected int             `json:"expected"`
	Items    []RoutineStatus `json:"items"`
}

type RoutineStatus struct {
	Type         ControlType `json:"type"`
	TemplateID   string      `json:"templateId"`
	TemplateName string      `json:"templateName"`
	Shift        Shift       `json:"shift"`
	Done         bool        `json:"done"`
	RunID        *string     `json:"runId"`
	DoneAt       *time.Time  `json:"doneAt"`
	DoneBy       *string     `json:"doneBy"`
}

type HomeConsumption struct {
	Done      bool       `json:"done"`
	ReadingID *string    `json:"readingId"`
	DoneAt    *time.Time `json:"doneAt"`
	DoneBy    *string    `json:"doneBy"`
}

// HomeAlerts sale del último control de cada tipo: valores fuera de rango y
// equipos apagados o fuera de servicio.
type HomeAlerts struct {
	OutOfRange []HomeAlert `json:"outOfRange"`
	Down       []HomeAlert `json:"down"`
}

type HomeAlert struct {
	RunID       string      `json:"runId"`
	Type        ControlType `json:"type"`
	PerformedAt time.Time   `json:"performedAt"`
	ItemID      string      `json:"itemId"`
	Key         string      `json:"key"`
	Section     string      `json:"section"`
	Label       string      `json:"label"`
	State       *ItemState  `json:"state"`
	Number      *float64    `json:"number"`
	Unit        *string     `json:"unit"`
	NormalMin   *float64    `json:"normalMin"`
	NormalMax   *float64    `json:"normalMax"`
}

type HomeLogbook struct {
	Pending int            `json:"pending"`
	Latest  []LogbookEntry `json:"latest"`
}
