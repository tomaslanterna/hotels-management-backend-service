package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type MeterKind string

const (
	MeterGas         MeterKind = "GAS"
	MeterWater       MeterKind = "WATER"
	MeterElectricity MeterKind = "ELECTRICITY"
)

// MaxMeterValue es el máximo de NUMERIC(14,2).
const MaxMeterValue = 999_999_999_999.99

type Meter struct {
	ID       string    `json:"id"`
	Kind     MeterKind `json:"kind"`
	Name     string    `json:"name"`
	Unit     string    `json:"unit"`
	Position int       `json:"position"`
	Active   bool      `json:"active"`
}

// ConsumptionReading es la lectura de un día: un valor por medidor y las
// habitaciones ocupadas.
type ConsumptionReading struct {
	ID             string         `json:"id"`
	Date           Date           `json:"date"`
	OccupiedRooms  int            `json:"occupiedRooms"`
	RecordedByID   string         `json:"recordedById"`
	RecordedByName string         `json:"recordedByName"`
	RecordedAt     time.Time      `json:"recordedAt"`
	Notes          *string        `json:"notes"`
	Readings       []MeterReading `json:"readings"`
	// Compatibilidad con la versión anterior del front.
	GasReading   *float64 `json:"gasReading"`
	WaterReading *float64 `json:"waterReading"`
}

// MeterReading es el valor de un medidor. Consumption es lo consumido desde
// esta lectura hasta la siguiente (PeriodDays días); null si todavía no hay
// lectura siguiente o si se cambió el medidor. PerRoom es null si no hubo
// habitaciones ocupadas. PerKitchenDay es solo del gas, que se reparte por
// cocina: consumo / cocinas del hotel / días del período.
type MeterReading struct {
	MeterID       string         `json:"meterId"`
	Kind          MeterKind      `json:"kind"`
	Name          string         `json:"name"`
	Unit          string         `json:"unit"`
	Value         float64        `json:"value"`
	MeterReplaced bool           `json:"meterReplaced"`
	Consumption   *float64       `json:"consumption"`
	PeriodDays    *int           `json:"periodDays"`
	PerRoom       *float64       `json:"perRoom"`
	PerKitchenDay *float64       `json:"perKitchenDay"`
	Next          *MeterNeighbor `json:"-"` // la lectura siguiente del medidor (la carga el repositorio)
}

// MeterNeighbor es la lectura anterior o siguiente de un medidor.
type MeterNeighbor struct {
	Date     Date
	Value    float64
	Replaced bool
}

func round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

// Compute calcula consumo, días y consumo por habitación de cada medidor, el
// del gas por cocina y día (kitchens es la cantidad de cocinas del hotel), y
// completa los campos de compatibilidad.
func (c *ConsumptionReading) Compute(kitchens int) {
	c.GasReading, c.WaterReading = nil, nil
	for i := range c.Readings {
		r := &c.Readings[i]
		r.Consumption, r.PeriodDays, r.PerRoom, r.PerKitchenDay = nil, nil, nil, nil
		if n := r.Next; n != nil && !n.Replaced {
			cons := round(n.Value-r.Value, 2)
			days := int(n.Date.Time().Sub(c.Date.Time()).Hours() / 24)
			r.Consumption, r.PeriodDays = &cons, &days
			if c.OccupiedRooms > 0 {
				per := round(cons/float64(c.OccupiedRooms), 3)
				r.PerRoom = &per
			}
			if r.Kind == MeterGas && kitchens > 0 && days > 0 {
				per := round(cons/float64(kitchens)/float64(days), 3)
				r.PerKitchenDay = &per
			}
		}
		v := r.Value
		switch {
		case r.Kind == MeterGas && c.GasReading == nil:
			c.GasReading = &v
		case r.Kind == MeterWater && c.WaterReading == nil:
			c.WaterReading = &v
		}
	}
}

// CreateConsumptionReadingRequest: el id (UUID) lo genera el cliente; si no
// viene, lo genera el servidor (y un reintento daría 409 por la fecha).
// gasReading/waterReading se aceptan en lugar de readings (versión anterior del front).
type CreateConsumptionReadingRequest struct {
	ID            string              `json:"id"`
	Date          string              `json:"date"`
	OccupiedRooms *int                `json:"occupiedRooms"`
	Readings      []MeterReadingInput `json:"readings"`
	GasReading    *float64            `json:"gasReading"`
	WaterReading  *float64            `json:"waterReading"`
	Notes         *string             `json:"notes"`
}

type MeterReadingInput struct {
	MeterID       string   `json:"meterId"`
	Value         *float64 `json:"value"`
	MeterReplaced bool     `json:"meterReplaced"`
}

type NewConsumptionReading struct {
	ID            string
	HotelID       string
	Date          Date
	OccupiedRooms int
	RecordedBy    string
	RecordedAt    time.Time
	Notes         *string
	Values        []NewMeterValue
}

type NewMeterValue struct {
	MeterID  string
	Value    float64
	Replaced bool
}

// BuildMeterValues arma un valor por cada medidor activo (todos obligatorios).
func BuildMeterValues(meters []Meter, req CreateConsumptionReadingRequest) ([]NewMeterValue, error) {
	in := append([]MeterReadingInput(nil), req.Readings...)
	legacy := map[MeterKind]*float64{MeterGas: req.GasReading, MeterWater: req.WaterReading}
	for _, kind := range []MeterKind{MeterGas, MeterWater} {
		if legacy[kind] == nil {
			continue
		}
		for _, m := range meters {
			if m.Active && m.Kind == kind {
				in = append(in, MeterReadingInput{MeterID: m.ID, Value: legacy[kind]})
				break
			}
		}
	}
	byID := map[string]Meter{}
	for _, m := range meters {
		if m.Active {
			byID[m.ID] = m
		}
	}
	got := map[string]NewMeterValue{}
	for _, r := range in {
		m, ok := byID[r.MeterID]
		if !ok {
			return nil, FieldError("readings", "el medidor "+r.MeterID+" no existe o está inactivo")
		}
		if _, dup := got[m.ID]; dup {
			return nil, FieldError("readings", m.Name+": la lectura está repetida")
		}
		if r.Value == nil {
			return nil, FieldError("readings", m.Name+": falta la lectura")
		}
		v := *r.Value
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > MaxMeterValue {
			return nil, FieldError("readings", m.Name+": la lectura tiene que ser un número positivo")
		}
		got[m.ID] = NewMeterValue{MeterID: m.ID, Value: round(v, 2), Replaced: r.MeterReplaced}
	}
	out := make([]NewMeterValue, 0, len(byID))
	for _, m := range meters {
		if !m.Active {
			continue
		}
		v, ok := got[m.ID]
		if !ok {
			return nil, FieldError("readings", "falta la lectura de "+m.Name)
		}
		out = append(out, v)
	}
	return out, nil
}

// CheckMonotonic valida que las lecturas no bajen respecto de la anterior ni
// superen a la siguiente (salvo cambio de medidor).
func CheckMonotonic(meters []Meter, values []NewMeterValue, prev, next map[string]MeterNeighbor) error {
	names := map[string]string{}
	for _, m := range meters {
		names[m.ID] = m.Name
	}
	for _, v := range values {
		if p, ok := prev[v.MeterID]; ok && !v.Replaced && v.Value < p.Value {
			return &Error{Kind: KindValidation, Code: "READING_DECREASED", Field: "readings", Message: fmt.Sprintf(
				"%s: la lectura (%s) es menor que la del %s (%s). Si se cambió el medidor, marcá meterReplaced",
				names[v.MeterID], fmtNum(v.Value), p.Date, fmtNum(p.Value))}
		}
		if n, ok := next[v.MeterID]; ok && !n.Replaced && n.Value < v.Value {
			return &Error{Kind: KindValidation, Code: "READING_DECREASED", Field: "readings", Message: fmt.Sprintf(
				"%s: la lectura (%s) es mayor que la del %s (%s)", names[v.MeterID], fmtNum(v.Value), n.Date, fmtNum(n.Value))}
		}
	}
	return nil
}

func fmtNum(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}
