package domain

import (
	"math"
	"strings"
	"time"
)

// ── Equipos ─────────────────────────────────────────────────────────────────

type EquipmentSystem string

const (
	SystemElectrical EquipmentSystem = "ELECTRICAL"
	SystemPumps      EquipmentSystem = "PUMPS"
	SystemFire       EquipmentSystem = "FIRE"
	SystemHVAC       EquipmentSystem = "HVAC"
	SystemHotWater   EquipmentSystem = "HOT_WATER"
	SystemSolar      EquipmentSystem = "SOLAR"
	SystemPool       EquipmentSystem = "POOL"
)

func (s EquipmentSystem) Valid() bool {
	switch s {
	case SystemElectrical, SystemPumps, SystemFire, SystemHVAC, SystemHotWater, SystemSolar, SystemPool:
		return true
	}
	return false
}

type Equipment struct {
	ID        string          `json:"id"`
	System    EquipmentSystem `json:"system"`
	Code      *string         `json:"code"`
	Name      string          `json:"name"`
	SectorID  *string         `json:"sectorId"`
	Sector    *string         `json:"sector"`
	Active    bool            `json:"active"`
	CreatedAt time.Time       `json:"createdAt"`
}

// EquipmentRequest sirve para crear y editar. En la edición, los campos que no
// vienen no cambian; code y sectorId en null se borran.
type EquipmentRequest struct {
	System   *string          `json:"system"`
	Code     Optional[string] `json:"code"`
	Name     *string          `json:"name"`
	SectorID Optional[string] `json:"sectorId"`
	Active   *bool            `json:"active"`
}

func (r *EquipmentRequest) Validate(creating bool) error {
	if r.Name != nil {
		n := strings.TrimSpace(*r.Name)
		r.Name = &n
	}
	if (creating && r.Name == nil) || (r.Name != nil && (*r.Name == "" || len(*r.Name) > 120)) {
		return FieldError("name", "el nombre es obligatorio (hasta 120 caracteres)")
	}
	if creating && r.System == nil {
		return FieldError("system", "el sistema es obligatorio")
	}
	if r.System != nil {
		s := strings.ToUpper(strings.TrimSpace(*r.System))
		r.System = &s
		if !EquipmentSystem(s).Valid() {
			return FieldError("system", "sistema inválido: ELECTRICAL, PUMPS, FIRE, HVAC, HOT_WATER, SOLAR o POOL")
		}
	}
	if r.Code.Value != nil {
		c := strings.ToUpper(strings.TrimSpace(*r.Code.Value))
		if c == "" {
			r.Code.Value = nil
		} else if len(c) > 30 {
			return FieldError("code", "el código puede tener hasta 30 caracteres")
		} else {
			r.Code.Value = &c
		}
	}
	if r.SectorID.Value != nil && strings.TrimSpace(*r.SectorID.Value) == "" {
		r.SectorID.Value = nil
	}
	return nil
}

// ── Plantillas de control ───────────────────────────────────────────────────

// ControlType es el tipo de rutina: check list diario, rutina de agua caliente
// (SAC, incluida el agua caliente de la piscina) o rutina de la piscina (agua,
// equipos y válvulas).
type ControlType string

const (
	ControlDailyChecklist  ControlType = "DAILY_CHECKLIST"
	ControlHotWaterRoutine ControlType = "HOT_WATER_ROUTINE"
	ControlPoolRoutine     ControlType = "POOL_ROUTINE"
)

// ControlTypes son todos los tipos, en el orden en que se muestran.
var ControlTypes = []ControlType{ControlDailyChecklist, ControlHotWaterRoutine, ControlPoolRoutine}

func ParseControlType(s string) (ControlType, error) {
	t := ControlType(strings.ToUpper(strings.TrimSpace(s)))
	switch t {
	case ControlDailyChecklist, ControlHotWaterRoutine, ControlPoolRoutine:
		return t, nil
	}
	return "", FieldError("type", "tipo inválido: DAILY_CHECKLIST, HOT_WATER_ROUTINE o POOL_ROUTINE")
}

type Shift string

const (
	ShiftMorning   Shift = "MORNING"
	ShiftAfternoon Shift = "AFTERNOON"
	ShiftNight     Shift = "NIGHT"
)

func ParseShift(s string) (Shift, error) {
	sh := Shift(strings.ToUpper(strings.TrimSpace(s)))
	switch sh {
	case ShiftMorning, ShiftAfternoon, ShiftNight:
		return sh, nil
	}
	return "", FieldError("shift", "turno inválido: MORNING, AFTERNOON o NIGHT")
}

// ShiftAt deduce el turno por la hora local del hotel: 06–14 mañana, 14–20
// tarde, 20–06 noche.
func ShiftAt(local time.Time) Shift {
	switch h := local.Hour(); {
	case h >= 6 && h < 14:
		return ShiftMorning
	case h >= 14 && h < 20:
		return ShiftAfternoon
	}
	return ShiftNight
}

type ItemKind string

const (
	ItemKindState  ItemKind = "STATE"
	ItemKindNumber ItemKind = "NUMBER"
	ItemKindText   ItemKind = "TEXT"
)

// StateOptions son los valores posibles de un ítem de estado.
type StateOptions string

const (
	StatesOnOff     StateOptions = "ON_OFF"      // ON / OFF
	StatesInService StateOptions = "IN_SERVICE"  // IN_SERVICE / OUT_OF_SERVICE
	StatesOkFail    StateOptions = "OK_FAIL"     // OK / FAIL (Bien / Falla)
	StatesOpenClose StateOptions = "OPEN_CLOSED" // OPEN / CLOSED (válvulas)
)

type ItemState string

const (
	StateOn           ItemState = "ON"
	StateOff          ItemState = "OFF"
	StateInService    ItemState = "IN_SERVICE"
	StateOutOfService ItemState = "OUT_OF_SERVICE"
	StateOK           ItemState = "OK"
	StateFail         ItemState = "FAIL"
	StateOpen         ItemState = "OPEN"
	StateClosed       ItemState = "CLOSED"
)

// Allows indica si el estado vale para estas opciones.
func (o StateOptions) Allows(s ItemState) bool {
	switch o {
	case StatesOnOff:
		return s == StateOn || s == StateOff
	case StatesInService:
		return s == StateInService || s == StateOutOfService
	case StatesOkFail:
		return s == StateOK || s == StateFail
	case StatesOpenClose:
		return s == StateOpen || s == StateClosed
	}
	return false
}

// Down: equipo apagado, fuera de servicio o con falla (alerta en Inicio). Una
// válvula abierta o cerrada no es una alerta. La misma lista está en el conteo
// de postgres_control_repository.go (runSelect).
func (s ItemState) Down() bool { return s == StateOff || s == StateOutOfService || s == StateFail }

// Alerts indica si un estado de este tipo de control va como alerta en Inicio.
// En la rutina de la piscina solo alerta un equipo con falla: la caldera de la
// piscina pasa meses fuera de servicio sin que sea una avería.
func (t ControlType) Alerts(s ItemState) bool {
	if t == ControlPoolRoutine {
		return s == StateFail
	}
	return s.Down()
}

type ControlTemplate struct {
	ID             string                `json:"id"`
	Type           ControlType           `json:"type"`
	Name           string                `json:"name"`
	ExpectedShifts []Shift               `json:"expectedShifts"`
	Version        int                   `json:"version"`
	Active         bool                  `json:"active"`
	Items          []ControlTemplateItem `json:"items"`
}

type ControlTemplateItem struct {
	ID           string        `json:"id"`
	TemplateID   string        `json:"templateId"`
	Key          string        `json:"key"`
	Section      string        `json:"section"`
	EquipmentID  *string       `json:"equipmentId"`
	Label        string        `json:"label"`
	Kind         ItemKind      `json:"kind"`
	StateOptions *StateOptions `json:"stateOptions"`
	Unit         *string       `json:"unit"`
	NormalMin    *float64      `json:"normalMin"`
	NormalMax    *float64      `json:"normalMax"`
	Position     int           `json:"position"`
	Active       bool          `json:"active"`
}

// OutOfRange indica si un valor numérico queda fuera del estándar del ítem.
func (i ControlTemplateItem) OutOfRange(v float64) bool {
	return (i.NormalMin != nil && v < *i.NormalMin) || (i.NormalMax != nil && v > *i.NormalMax)
}

// Standard es un ítem numérico con su rango normal (pantalla «Estándares»).
type Standard struct {
	ItemID       string      `json:"itemId"`
	TemplateID   string      `json:"templateId"`
	TemplateType ControlType `json:"templateType"`
	TemplateName string      `json:"templateName"`
	Section      string      `json:"section"`
	Key          string      `json:"key"`
	Label        string      `json:"label"`
	Unit         *string     `json:"unit"`
	NormalMin    *float64    `json:"normalMin"`
	NormalMax    *float64    `json:"normalMax"`
}

// UpdateControlItemRequest edita un ítem (ADMIN). normalMin/normalMax/unit en
// null se borran; los que no vienen no cambian.
type UpdateControlItemRequest struct {
	Label     *string           `json:"label"`
	Unit      Optional[string]  `json:"unit"`
	NormalMin Optional[float64] `json:"normalMin"`
	NormalMax Optional[float64] `json:"normalMax"`
	Position  *int              `json:"position"`
	Active    *bool             `json:"active"`
}

// Apply devuelve el ítem con los cambios aplicados y validados, o nil si no cambia nada.
func (r UpdateControlItemRequest) Apply(cur ControlTemplateItem) (*ControlTemplateItem, error) {
	if r.Label == nil && !r.Unit.Set && !r.NormalMin.Set && !r.NormalMax.Set && r.Position == nil && r.Active == nil {
		return nil, nil
	}
	next := cur
	if r.Label != nil {
		l := strings.TrimSpace(*r.Label)
		if l == "" || len(l) > 120 {
			return nil, FieldError("label", "el nombre es obligatorio (hasta 120 caracteres)")
		}
		next.Label = l
	}
	if r.Unit.Set {
		next.Unit = nil
		if r.Unit.Value != nil {
			if u := strings.TrimSpace(*r.Unit.Value); u != "" {
				if len(u) > 20 {
					return nil, FieldError("unit", "la unidad puede tener hasta 20 caracteres")
				}
				next.Unit = &u
			}
		}
	}
	if r.NormalMin.Set {
		next.NormalMin = r.NormalMin.Value
	}
	if r.NormalMax.Set {
		next.NormalMax = r.NormalMax.Value
	}
	if (r.NormalMin.Value != nil || r.NormalMax.Value != nil) && cur.Kind != ItemKindNumber {
		return nil, FieldError("normalMin", "solo los ítems numéricos tienen rango normal")
	}
	for _, v := range []*float64{next.NormalMin, next.NormalMax} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || math.Abs(*v) > 1e6) {
			return nil, FieldError("normalMin", "valor fuera de rango")
		}
	}
	if next.NormalMin != nil && next.NormalMax != nil && *next.NormalMin > *next.NormalMax {
		return nil, FieldError("normalMin", "el mínimo no puede ser mayor que el máximo")
	}
	if r.Position != nil {
		next.Position = *r.Position
	}
	if r.Active != nil {
		next.Active = *r.Active
	}
	return &next, nil
}

// ── Ejecuciones de control ──────────────────────────────────────────────────

type ControlRun struct {
	ID              string         `json:"id"`
	Type            ControlType    `json:"type"`
	TemplateID      string         `json:"templateId"`
	TemplateName    string         `json:"templateName"`
	TemplateVersion int            `json:"templateVersion"`
	OperatorID      string         `json:"operatorId"`
	OperatorName    string         `json:"operatorName"`
	Shift           Shift          `json:"shift"`
	PerformedAt     time.Time      `json:"performedAt"`
	LocalDate       Date           `json:"localDate"`
	Notes           *string        `json:"notes"`
	CreatedAt       time.Time      `json:"createdAt"`
	OutOfRangeCount int            `json:"outOfRangeCount"`
	DownCount       int            `json:"downCount"` // equipos OFF o fuera de servicio
	Values          []ControlValue `json:"values,omitempty"`
	Photos          []Attachment   `json:"photos,omitempty"`
}

type ControlValue struct {
	ItemID     string     `json:"itemId"`
	Key        string     `json:"key"`
	Section    string     `json:"section"`
	Label      string     `json:"label"`
	Kind       ItemKind   `json:"kind"`
	State      *ItemState `json:"state"`
	Number     *float64   `json:"number"`
	Text       *string    `json:"text"`
	Unit       *string    `json:"unit"`
	NormalMin  *float64   `json:"normalMin"` // estándar vigente cuando se cargó
	NormalMax  *float64   `json:"normalMax"`
	OutOfRange bool       `json:"outOfRange"`
}

// CreateControlRunRequest: el id (UUID) lo genera el cliente, así un reintento
// (o la sincronización offline) no duplica el control. La plantilla se elige
// por templateId o por type (la activa de ese tipo).
type CreateControlRunRequest struct {
	ID          string              `json:"id"`
	Type        string              `json:"type"`
	TemplateID  *string             `json:"templateId"`
	Shift       string              `json:"shift"`
	PerformedAt *time.Time          `json:"performedAt"`
	Notes       *string             `json:"notes"`
	Values      []ControlValueInput `json:"values"`
}

// ControlValueInput identifica el ítem por itemId o por key.
type ControlValueInput struct {
	ItemID string   `json:"itemId"`
	Key    string   `json:"key"`
	State  *string  `json:"state"`
	Number *float64 `json:"number"`
	Text   *string  `json:"text"`
}

type ControlRunFilter struct {
	Type     ControlType
	From, To *Date // local_date, ambos inclusive
	// WithValues trae los valores de cada control (sin fotos), para listados
	// que muestran números por fila, como el historial de la piscina.
	WithValues bool
}

// NewControlRun es lo que se guarda.
type NewControlRun struct {
	ID              string
	HotelID         string
	TemplateID      string
	TemplateVersion int
	OperatorID      string
	Shift           Shift
	PerformedAt     time.Time
	LocalDate       Date
	Notes           *string
	Values          []NewControlValue
}

type NewControlValue struct {
	ItemID     string
	State      *ItemState
	Number     *float64
	Text       *string
	NormalMin  *float64
	NormalMax  *float64
	OutOfRange bool
}

// BuildValues valida los valores contra los ítems activos de la plantilla.
func BuildValues(items []ControlTemplateItem, in []ControlValueInput) ([]NewControlValue, error) {
	if len(in) == 0 {
		return nil, FieldError("values", "cargá al menos un valor")
	}
	byID := map[string]*ControlTemplateItem{}
	byKey := map[string]*ControlTemplateItem{}
	for i := range items {
		if items[i].Active {
			byID[items[i].ID] = &items[i]
			byKey[items[i].Key] = &items[i]
		}
	}
	seen := map[string]bool{}
	out := make([]NewControlValue, 0, len(in))
	for _, v := range in {
		item := byID[v.ItemID]
		if item == nil {
			item = byKey[strings.TrimSpace(v.Key)]
		}
		ref := v.ItemID
		if ref == "" {
			ref = v.Key
		}
		if item == nil {
			return nil, FieldError("values", "el ítem "+ref+" no existe en la plantilla")
		}
		if seen[item.ID] {
			return nil, FieldError("values", "el ítem "+item.Key+" está repetido")
		}
		seen[item.ID] = true
		nv := NewControlValue{ItemID: item.ID, NormalMin: item.NormalMin, NormalMax: item.NormalMax}
		switch item.Kind {
		case ItemKindState:
			if v.State == nil || v.Number != nil {
				return nil, FieldError("values", item.Label+": indicá el estado")
			}
			st := ItemState(strings.ToUpper(strings.TrimSpace(*v.State)))
			if item.StateOptions == nil || !item.StateOptions.Allows(st) {
				return nil, FieldError("values", item.Label+": estado inválido")
			}
			nv.State = &st
		case ItemKindNumber:
			if v.Number == nil || v.State != nil {
				return nil, FieldError("values", item.Label+": indicá el valor")
			}
			n := *v.Number
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e6 {
				return nil, FieldError("values", item.Label+": valor fuera de rango")
			}
			nv.Number = &n
			nv.OutOfRange = item.OutOfRange(n)
		case ItemKindText:
			if v.Text == nil || strings.TrimSpace(*v.Text) == "" {
				return nil, FieldError("values", item.Label+": el texto está vacío")
			}
			t := strings.TrimSpace(*v.Text)
			if len(t) > 500 {
				return nil, FieldError("values", item.Label+": el texto puede tener hasta 500 caracteres")
			}
			nv.Text = &t
		}
		out = append(out, nv)
	}
	return out, nil
}
