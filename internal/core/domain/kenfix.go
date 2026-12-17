package domain

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ken-Fix: plan de revisión preventiva de las habitaciones del hotel. Cada
// habitación se revisa 1, 2 o 3 veces por ciclo; si se encuentran problemas se
// abre un bloqueo (sacarla de venta) que se coordina con recepción.
//
// Todo lo que se deriva (última revisión válida, próxima fecha, vigencia,
// orden de prioridad, meta semanal) se calcula acá, a partir de las
// habitaciones y las revisiones guardadas. No se guarda en la base.

// ── Estados de una revisión ─────────────────────────────────────────────────

type KenfixStatus string

const (
	KenfixOK             KenfixStatus = "OK"
	KenfixOccupied       KenfixStatus = "OCCUPIED"        // ocupada al ir a revisar: no cuenta
	KenfixBlockPending   KenfixStatus = "BLOCK_PENDING"   // hay que coordinar el bloqueo con recepción
	KenfixBlockImmediate KenfixStatus = "BLOCK_IMMEDIATE" // se bloquea ya
	KenfixPendingReview  KenfixStatus = "PENDING_REVIEW"  // quedó pendiente de revisión: no cuenta
)

func ParseKenfixStatus(s string) (KenfixStatus, error) {
	switch st := KenfixStatus(strings.ToUpper(strings.TrimSpace(s))); st {
	case KenfixOK, KenfixOccupied, KenfixBlockPending, KenfixBlockImmediate, KenfixPendingReview:
		return st, nil
	}
	return "", FieldError("status", "estado inválido (OK, OCCUPIED, BLOCK_PENDING, BLOCK_IMMEDIATE o PENDING_REVIEW)")
}

// Counts indica si la revisión cuenta como hecha para el plan.
func (s KenfixStatus) Counts() bool {
	return s == KenfixOK || s == KenfixBlockPending || s == KenfixBlockImmediate
}

// OpensBlock indica si la revisión abre (o actualiza) un bloqueo.
func (s KenfixStatus) OpensBlock() bool { return s == KenfixBlockPending || s == KenfixBlockImmediate }

// ── Vigencia de una habitación ──────────────────────────────────────────────

type KenfixRoomState string

const (
	RoomUpToDate     KenfixRoomState = "UP_TO_DATE"     // al día
	RoomDueSoon      KenfixRoomState = "DUE_SOON"       // le toca pronto (dentro de la ventana de alerta)
	RoomOverdue      KenfixRoomState = "OVERDUE"        // vencida
	RoomNeverChecked KenfixRoomState = "NEVER"          // sin revisar
	RoomOutOfService KenfixRoomState = "OUT_OF_SERVICE" // fuera de servicio: sale de listas, metas y conteos
)

// Due: ya le toca (vencida, sin revisar o dentro de la ventana de alerta).
func (s KenfixRoomState) Due() bool {
	return s == RoomDueSoon || s == RoomOverdue || s == RoomNeverChecked
}

// ── Bloqueos ────────────────────────────────────────────────────────────────

type KenfixBlockStatus string

const (
	BlockOpen      KenfixBlockStatus = "OPEN"
	BlockDone      KenfixBlockStatus = "DONE"
	BlockCancelled KenfixBlockStatus = "CANCELLED"
	// BlocksClosed es solo un filtro de listado: hechos o anulados.
	BlocksClosed KenfixBlockStatus = "CLOSED"
)

// ── Configuración ───────────────────────────────────────────────────────────

// DefaultKenfixChecklist son los 14 puntos por defecto (editables por ADMIN).
var DefaultKenfixChecklist = []string{
	"Puerta, marco y cerradura", "Piso y zócalos", "Pintura", "Muebles y fieltros", "Cortina roller",
	"Iluminación", "Enchufes y TV", "Baño: pastina y sellados", "Baño: sarro en rosetas y grifería",
	"Desagües y pérdidas", "Ventilación y extractor", "Aire acondicionado", "Ventana", "Caja fuerte",
}

// KenfixSettings son los parámetros del plan de un hotel.
type KenfixSettings struct {
	CycleMonths           int        `json:"cycleMonths"`           // ciclo del plan (6)
	AlertDays             int        `json:"alertDays"`             // ventana de alerta base, se divide por la frecuencia (30)
	MinDaysBetweenReviews int        `json:"minDaysBetweenReviews"` // revisiones más juntas cuentan como una (14; 0 = solo el mismo día)
	ArrivalCutoff         string     `json:"arrivalCutoff"`         // "HH:MM": hasta esa hora entran las libres con llegada (12:00)
	BlockReleaseTime      string     `json:"blockReleaseTime"`      // "HH:MM": las bloqueadas se liberan a esa hora (12:00)
	StaleUnscheduledDays  int        `json:"staleUnscheduledDays"`  // aviso de bloqueo sin fecha (7)
	ChecklistItems        []string   `json:"checklistItems"`
	LastBlockExportAt     *time.Time `json:"lastBlockExportAt"` // último PDF para recepción
	UpdatedAt             *time.Time `json:"updatedAt"`
}

func DefaultKenfixSettings() KenfixSettings {
	return KenfixSettings{
		CycleMonths: 6, AlertDays: 30, MinDaysBetweenReviews: 14, ArrivalCutoff: "12:00", BlockReleaseTime: "12:00",
		StaleUnscheduledDays: 7, ChecklistItems: append([]string(nil), DefaultKenfixChecklist...),
	}
}

// CycleDays: un mes del ciclo son 30 días (6 meses = 180 días).
func (s KenfixSettings) CycleDays() int { return s.CycleMonths * 30 }

// IntervalDays: cada cuánto se revisa una habitación según su frecuencia
// (3× → 60 días, 2× → 90, 1× → 180 con el ciclo de 6 meses).
func (s KenfixSettings) IntervalDays(freq int) int {
	return int(math.Round(float64(s.CycleDays()) / float64(clampFreq(freq))))
}

// AlertWindowDays: cuántos días antes "le toca pronto" (3× → 10, 2× → 15, 1× → 30).
func (s KenfixSettings) AlertWindowDays(freq int) int {
	return int(math.Round(float64(s.AlertDays) / float64(clampFreq(freq))))
}

func clampFreq(f int) int {
	if f < 1 {
		return 1
	}
	if f > 3 {
		return 3
	}
	return f
}

// KenfixSettingsRequest es el PUT /kenfix/settings: los campos que no vienen no cambian.
type KenfixSettingsRequest struct {
	CycleMonths           *int      `json:"cycleMonths"`
	AlertDays             *int      `json:"alertDays"`
	MinDaysBetweenReviews *int      `json:"minDaysBetweenReviews"`
	ArrivalCutoff         *string   `json:"arrivalCutoff"`
	BlockReleaseTime      *string   `json:"blockReleaseTime"`
	StaleUnscheduledDays  *int      `json:"staleUnscheduledDays"`
	ChecklistItems        *[]string `json:"checklistItems"`
}

// Apply valida el pedido y devuelve la configuración nueva.
func (r KenfixSettingsRequest) Apply(cur KenfixSettings) (KenfixSettings, error) {
	out := cur
	ints := []struct {
		field    string
		v        *int
		min, max int
		dst      *int
	}{
		{"cycleMonths", r.CycleMonths, 1, 24, &out.CycleMonths},
		{"alertDays", r.AlertDays, 0, 180, &out.AlertDays},
		{"minDaysBetweenReviews", r.MinDaysBetweenReviews, 0, 90, &out.MinDaysBetweenReviews},
		{"staleUnscheduledDays", r.StaleUnscheduledDays, 1, 90, &out.StaleUnscheduledDays},
	}
	for _, f := range ints {
		if f.v == nil {
			continue
		}
		if *f.v < f.min || *f.v > f.max {
			return cur, FieldError(f.field, "tiene que estar entre "+strconv.Itoa(f.min)+" y "+strconv.Itoa(f.max))
		}
		*f.dst = *f.v
	}
	for _, c := range []struct {
		field string
		v     *string
		dst   *string
	}{{"arrivalCutoff", r.ArrivalCutoff, &out.ArrivalCutoff}, {"blockReleaseTime", r.BlockReleaseTime, &out.BlockReleaseTime}} {
		if c.v == nil {
			continue
		}
		t, err := ParseClock(c.field, c.v)
		if err != nil {
			return cur, err
		}
		if t == nil {
			return cur, FieldError(c.field, "la hora es obligatoria (HH:MM)")
		}
		*c.dst = *t
	}
	if r.ChecklistItems != nil {
		items, err := NormalizeChecklistItems(*r.ChecklistItems)
		if err != nil {
			return cur, err
		}
		out.ChecklistItems = items
	}
	return out, nil
}

// NormalizeChecklistItems recorta, saca vacíos y repetidos. Entre 1 y 30 puntos.
func NormalizeChecklistItems(items []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, it := range items {
		v := strings.Join(strings.Fields(it), " ")
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		if len([]rune(v)) > 80 {
			return nil, FieldError("checklistItems", "cada punto puede tener hasta 80 caracteres")
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	if len(out) == 0 || len(out) > 30 {
		return nil, FieldError("checklistItems", "el checklist tiene que tener entre 1 y 30 puntos")
	}
	return out, nil
}

// ── Habitaciones ────────────────────────────────────────────────────────────

// KenfixRoom es una habitación del catálogo del hotel. UsageNights (noches
// ocupadas del año) es un dato interno para ordenar: nunca se muestra.
type KenfixRoom struct {
	ID           string  `json:"-"`
	Number       int     `json:"number"`
	Frequency    int     `json:"frequency"`
	OutOfService bool    `json:"outOfService"`
	UsageNights  *int    `json:"-"`
	Notes        *string `json:"notes"`
}

// MaxKenfixRooms limita el catálogo de un hotel.
const MaxKenfixRooms = 2000

// ParseRoomNumber acepta "0205", "205" o " 205 " y devuelve 205. Solo dígitos.
func ParseRoomNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 6 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ValidRoomNumber: entre 1 y 99999.
func ValidRoomNumber(n int) bool { return n > 0 && n <= 99999 }

// Floor es el piso de una habitación (1006 → 10, 203 → 2).
func Floor(n int) int { return n / 100 }

type KenfixRoomPatch struct {
	Frequency    *int             `json:"frequency"`
	OutOfService *bool            `json:"outOfService"`
	Notes        Optional[string] `json:"notes"`
}

// KenfixRoomsRequest: PUT /kenfix/rooms (alta masiva).
type KenfixRoomsRequest struct {
	Numbers []int `json:"numbers"`
}

// KenfixFrequenciesRequest: PUT /kenfix/rooms/frequencies. Las que no están en
// ninguna de las dos listas quedan en 1×.
type KenfixFrequenciesRequest struct {
	Three []int `json:"three"`
	Two   []int `json:"two"`
}

// KenfixUsageRequest: PUT /kenfix/rooms/usage (número → noches ocupadas del año).
type KenfixUsageRequest struct {
	Items []KenfixUsageItem `json:"items"`
}

type KenfixUsageItem struct {
	Room   int `json:"room"`
	Nights int `json:"nights"`
}

// KenfixBulkResult resume una carga masiva: los números desconocidos se ignoran.
type KenfixBulkResult struct {
	Applied int   `json:"applied"`
	Added   int   `json:"added,omitempty"`
	Ignored []int `json:"ignored"`
}

// ── Revisiones ──────────────────────────────────────────────────────────────

const (
	ChecklistOK      = "OK"
	ChecklistProblem = "PROBLEM"
)

// KenfixCheck es el resultado de un punto del checklist.
type KenfixCheck struct {
	Item   string `json:"item"`
	Result string `json:"result"` // OK | PROBLEM
}

// NormalizeChecklist valida el resultado del checklist. No exige que los
// puntos estén en la configuración actual: una revisión vieja puede tener
// puntos que después se renombraron.
func NormalizeChecklist(in []KenfixCheck) ([]KenfixCheck, error) {
	out := []KenfixCheck{}
	seen := map[string]bool{}
	if len(in) > 50 {
		return nil, FieldError("checklist", "demasiados puntos en el checklist")
	}
	for _, c := range in {
		item := strings.Join(strings.Fields(c.Item), " ")
		if item == "" || len([]rune(item)) > 80 {
			return nil, FieldError("checklist", "cada punto del checklist necesita un nombre (hasta 80 caracteres)")
		}
		res := strings.ToUpper(strings.TrimSpace(c.Result))
		if res != ChecklistOK && res != ChecklistProblem {
			return nil, FieldError("checklist", "el resultado de cada punto tiene que ser OK o PROBLEM")
		}
		if seen[strings.ToLower(item)] {
			return nil, FieldError("checklist", "hay puntos repetidos en el checklist")
		}
		seen[strings.ToLower(item)] = true
		out = append(out, KenfixCheck{Item: item, Result: res})
	}
	return out, nil
}

// ProblemItems devuelve los puntos marcados con problema.
func ProblemItems(cl []KenfixCheck) []string {
	out := []string{}
	for _, c := range cl {
		if c.Result == ChecklistProblem {
			out = append(out, c.Item)
		}
	}
	return out
}

// KenfixReview es una revisión tal como la ve el cliente.
type KenfixReview struct {
	ID            string        `json:"id"`
	RoomID        string        `json:"-"`
	Room          int           `json:"room"`
	Date          Date          `json:"date"`
	Status        KenfixStatus  `json:"status"`
	BlockPriority *Priority     `json:"blockPriority"`
	BlockDate     *Date         `json:"blockDate"`
	Details       string        `json:"details"`
	Checklist     []KenfixCheck `json:"checklist"`
	BlockID       *string       `json:"blockId"` // bloqueo que abrió o actualizó esta revisión
	CreatedByID   string        `json:"createdById"`
	CreatedByName string        `json:"createdByName"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedByID   *string       `json:"updatedById"`
	UpdatedByName *string       `json:"updatedByName"`
	UpdatedAt     *time.Time    `json:"updatedAt"`
	Photos        []Attachment  `json:"photos"`

	// Calculados (ver ComputeKenfixPlan)
	CountsForPlan bool    `json:"countsForPlan"` // es la revisión válida de su grupo
	WasDue        bool    `json:"wasDue"`        // a la habitación ya le tocaba (cuenta para la meta)
	SupersededBy  *string `json:"supersededBy"`  // otra revisión cargada antes de los días mínimos la reemplaza
}

// Fields devuelve los campos editables de la revisión.
func (r KenfixReview) Fields() KenfixReviewFields {
	return KenfixReviewFields{Date: r.Date, Status: r.Status, BlockPriority: r.BlockPriority, BlockDate: r.BlockDate,
		Details: r.Details, Checklist: r.Checklist}
}

// KenfixReviewRequest: POST /kenfix/reviews.
type KenfixReviewRequest struct {
	ID            string        `json:"id"`
	Room          int           `json:"room"`
	Date          string        `json:"date"` // AAAA-MM-DD; vacío = hoy
	Status        string        `json:"status"`
	BlockPriority *string       `json:"blockPriority"`
	BlockDate     *string       `json:"blockDate"`
	Details       string        `json:"details"`
	Checklist     []KenfixCheck `json:"checklist"`
	// CloseOpenBlock: con OK, cierra como hecho el bloqueo abierto de la habitación.
	CloseOpenBlock bool `json:"closeOpenBlock"`
}

// KenfixReviewPatch: PATCH /kenfix/reviews/{id}. Lo que no viene no cambia.
type KenfixReviewPatch struct {
	Date           *string          `json:"date"`
	Status         *string          `json:"status"`
	BlockPriority  Optional[string] `json:"blockPriority"`
	BlockDate      Optional[string] `json:"blockDate"`
	Details        *string          `json:"details"`
	Checklist      *[]KenfixCheck   `json:"checklist"`
	CloseOpenBlock bool             `json:"closeOpenBlock"`
}

// KenfixReviewFields son los campos validados de una revisión.
type KenfixReviewFields struct {
	Date          Date
	Status        KenfixStatus
	BlockPriority *Priority
	BlockDate     *Date
	Details       string
	Checklist     []KenfixCheck
}

// maxKenfixHistory: no se aceptan revisiones de hace más de 5 años.
const maxKenfixHistoryDays = 5 * 366

// ValidateKenfixReview valida y normaliza los campos según el estado:
// con un estado que no abre bloqueo no hay prioridad ni fecha de bloqueo; con
// un bloqueo la prioridad es obligatoria (por defecto Media) y la fecha solo
// va con "pendiente de coordinar".
func ValidateKenfixReview(today Date, f KenfixReviewFields, priority *string, blockDate *string) (KenfixReviewFields, error) {
	if f.Date > today {
		return f, FieldError("date", "la fecha de la revisión no puede ser futura")
	}
	if f.Date < today.AddDays(-maxKenfixHistoryDays) {
		return f, FieldError("date", "la fecha de la revisión es demasiado vieja")
	}
	f.Details = strings.TrimSpace(f.Details)
	if len(f.Details) > 4000 {
		return f, FieldError("details", "el detalle puede tener hasta 4000 caracteres")
	}
	cl, err := NormalizeChecklist(f.Checklist)
	if err != nil {
		return f, err
	}
	f.Checklist = cl
	f.BlockPriority, f.BlockDate = nil, nil
	hasPriority := priority != nil && strings.TrimSpace(*priority) != ""
	hasDate := blockDate != nil && strings.TrimSpace(*blockDate) != ""
	if !f.Status.OpensBlock() {
		if hasPriority {
			return f, FieldError("blockPriority", "la prioridad de bloqueo solo va cuando hay que bloquear la habitación")
		}
		if hasDate {
			return f, FieldError("blockDate", "la fecha de bloqueo solo va cuando hay que bloquear la habitación")
		}
		return f, nil
	}
	p := PriorityMedium
	if hasPriority {
		v, ok := ParsePriority(*priority)
		if !ok {
			return f, FieldError("blockPriority", "prioridad inválida (ALTA, MEDIA o BAJA)")
		}
		p = v
	}
	f.BlockPriority = &p
	if hasDate {
		if f.Status != KenfixBlockPending {
			return f, FieldError("blockDate", "un bloqueo inmediato no lleva fecha")
		}
		d, err := ParseKenfixBlockDate(today, "blockDate", *blockDate)
		if err != nil {
			return f, err
		}
		f.BlockDate = &d
	}
	return f, nil
}

// ParseKenfixBlockDate valida una fecha de bloqueo: de los últimos 2 años o
// del próximo año (recepción puede dar una fecha que ya pasó al importar).
func ParseKenfixBlockDate(today Date, field, s string) (Date, error) {
	d, err := ParseDate(field, strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	if d < today.AddDays(-2*366) || d > today.AddDays(366) {
		return "", FieldError(field, "la fecha de bloqueo tiene que ser de los últimos dos años o del próximo")
	}
	return d, nil
}

// ── Bloqueos ────────────────────────────────────────────────────────────────

// KenfixBlock es un bloqueo: trabajo pendiente que necesita la habitación fuera de venta.
type KenfixBlock struct {
	ID             string            `json:"id"`
	RoomID         string            `json:"-"`
	Room           int               `json:"room"`
	Immediate      bool              `json:"immediate"`
	Priority       Priority          `json:"priority"`
	Details        string            `json:"details"`
	DetectedOn     Date              `json:"detectedOn"`
	BlockDate      *Date             `json:"blockDate"`
	ReturnDate     *Date             `json:"returnDate"`
	Status         KenfixBlockStatus `json:"status"`
	OriginReviewID *string           `json:"originReviewId"`
	ProblemItems   []string          `json:"problemItems"`
	Photos         []Attachment      `json:"photos"`
	ClosedAt       *time.Time        `json:"closedAt"`
	ClosedByID     *string           `json:"closedById"`
	ClosedByName   *string           `json:"closedByName"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// KenfixBlockPatch: PATCH /kenfix/blocks/{id}. blockDate null = "Sin fecha".
type KenfixBlockPatch struct {
	Priority   *string          `json:"priority"`
	Details    *string          `json:"details"`
	BlockDate  Optional[string] `json:"blockDate"`
	ReturnDate Optional[string] `json:"returnDate"`
}

// KenfixBlockDatesRequest: POST /kenfix/blocks/dates (fechas importadas del
// reporte "Out of Order" de Opera).
type KenfixBlockDatesRequest struct {
	Items []KenfixBlockDateItem `json:"items"`
}

type KenfixBlockDateItem struct {
	Room       int     `json:"room"`
	BlockDate  string  `json:"blockDate"`
	ReturnDate *string `json:"returnDate"`
}

type KenfixBlockDatesResult struct {
	Applied []int `json:"applied"`
	// Ignored: habitaciones sin bloqueo abierto (o que no existen).
	Ignored []int `json:"ignored"`
}

// KenfixExportMark: POST /kenfix/blocks/exported.
type KenfixExportMark struct {
	PreviousExportAt *time.Time `json:"previousExportAt"`
	ExportedAt       time.Time  `json:"exportedAt"`
}

// ── Lista de libres del día (reporte de Opera) ──────────────────────────────

type KenfixVacancyItem struct {
	Room      int    `json:"room"`
	Arrival   bool   `json:"arrival"`
	RawStatus string `json:"rawStatus"`
}

type KenfixVacancyList struct {
	Date         Date                `json:"date"`
	LoadedAt     time.Time           `json:"loadedAt"`
	LoadedByID   string              `json:"loadedById"`
	LoadedByName string              `json:"loadedByName"`
	Items        []KenfixVacancyItem `json:"items"`
}

type KenfixVacancyRequest struct {
	Items []KenfixVacancyItem `json:"items"`
}

// KenfixVacancyResult: la lista guardada y cuántos números se ignoraron.
type KenfixVacancyResult struct {
	List    KenfixVacancyList `json:"list"`
	Ignored []int             `json:"ignored"`
}

// HasArrivalWord: Opera escribe "Departed/ Arrival", "Departed/Arrival" o "Arrival".
func HasArrivalWord(rawStatus string) bool {
	return strings.Contains(strings.ToLower(rawStatus), "arrival")
}

// ── Log de cambios ──────────────────────────────────────────────────────────

type KenfixAuditEntry struct {
	ID        string    `json:"id"`
	Entity    string    `json:"entity"` // REVIEW | BLOCK | ROOM | SETTINGS | VACANCY
	EntityID  string    `json:"entityId"`
	Room      *int      `json:"room"`
	Action    string    `json:"action"` // CREATED | UPDATED | DELETED | DONE | CANCELLED | REOPENED | ...
	Summary   string    `json:"summary"`
	ActorID   string    `json:"actorId"`
	ActorName string    `json:"actorName"`
	At        time.Time `json:"at"`
}

type NewKenfixAudit struct {
	HotelID  string
	Entity   string
	EntityID string
	Room     *int
	Action   string
	Summary  string
	ActorID  string
	At       time.Time
}

// ── Plan calculado ──────────────────────────────────────────────────────────

// KenfixRoomPlan es una habitación con su vigencia, lista para las pantallas.
type KenfixRoomPlan struct {
	Number       int             `json:"number"`
	Floor        int             `json:"floor"`
	Frequency    int             `json:"frequency"`
	OutOfService bool            `json:"outOfService"`
	Notes        *string         `json:"notes"`
	State        KenfixRoomState `json:"state"`
	Due          bool            `json:"due"` // ya le toca: entra a las listas
	// Última revisión válida (la que cuenta para el plan)
	LastReviewID     *string       `json:"lastReviewId"`
	LastReviewDate   *Date         `json:"lastReviewDate"`
	LastReviewStatus *KenfixStatus `json:"lastReviewStatus"`
	NextDueDate      *Date         `json:"nextDueDate"`
	AlertFrom        *Date         `json:"alertFrom"`
	// DaysToDue: días hasta la próxima fecha (negativo = vencida hace N días).
	DaysToDue *int `json:"daysToDue"`
	// PriorityRank: posición en el orden de prioridad (0 = la más urgente). Solo si Due.
	PriorityRank *int `json:"priorityRank"`
	// ValidReviewsInCycle: revisiones válidas en el último ciclo (cobertura).
	ValidReviewsInCycle int `json:"validReviewsInCycle"`
	// ReviewedThisWeek: tiene una revisión válida esta semana.
	ReviewedThisWeek bool    `json:"reviewedThisWeek"`
	OpenBlockID      *string `json:"openBlockId"`
}

// KenfixWeek es la meta semanal (semana de lunes a domingo).
type KenfixWeek struct {
	Start Date `json:"start"`
	End   Date `json:"end"`
	// Goal = revisiones por ciclo / semanas del ciclo, redondeado hacia arriba.
	Goal            int `json:"goal"`
	ReviewsPerCycle int `json:"reviewsPerCycle"`
	// Done: habitaciones a las que ya les tocaba y se revisaron esta semana.
	Done int `json:"done"`
	// DoneRooms y EarlyRooms (revisadas antes de tiempo, no cuentan para la meta).
	DoneRooms  []int `json:"doneRooms"`
	EarlyRooms []int `json:"earlyRooms"`
	// ListSize: tamaño de la lista de la semana (3 × meta).
	ListSize int `json:"listSize"`
}

// KenfixReviewFact es lo mínimo de una revisión para calcular el plan.
type KenfixReviewFact struct {
	ID        string
	RoomID    string
	Date      Date
	Status    KenfixStatus
	CreatedAt time.Time
}

// KenfixReviewFlags son los datos calculados de cada revisión.
type KenfixReviewFlags struct {
	CountsForPlan bool
	WasDue        bool
	SupersededBy  *string
}

// KenfixComputed es el resultado de ComputeKenfixPlan.
type KenfixComputed struct {
	Rooms   []KenfixRoomPlan // en el orden del catálogo (por número)
	Week    KenfixWeek
	Reviews map[string]KenfixReviewFlags // por id de revisión
}

// KenfixPlan es la respuesta de GET /kenfix/plan.
type KenfixPlan struct {
	Today    Date               `json:"today"`
	Now      time.Time          `json:"now"`
	Timezone string             `json:"timezone"`
	Settings KenfixSettings     `json:"settings"`
	Week     KenfixWeek         `json:"week"`
	Rooms    []KenfixRoomPlan   `json:"rooms"`
	Blocks   []KenfixBlock      `json:"blocks"` // abiertos
	Vacancy  *KenfixVacancyList `json:"vacancy"`
	// UsageLoaded: cuántas habitaciones tienen cargado el uso del año (el dato no se muestra).
	UsageLoaded int `json:"usageLoaded"`
}

// daysBetween: b - a en días.
func daysBetween(a, b Date) int {
	return int(math.Round(b.Time().Sub(a.Time()).Hours() / 24))
}

// WeekStart es el lunes de la semana de d.
func WeekStart(d Date) Date {
	wd := int(d.Time().Weekday()) // domingo = 0
	return d.AddDays(-((wd + 6) % 7))
}

// WeeklyGoal: Σ frecuencias de las habitaciones en servicio / semanas del ciclo,
// redondeado hacia arriba (14×3 + 23×2 + 55×1 = 143 en 180/7 semanas → 6).
func WeeklyGoal(s KenfixSettings, rooms []KenfixRoom) (goal, perCycle int) {
	for _, r := range rooms {
		if !r.OutOfService {
			perCycle += clampFreq(r.Frequency)
		}
	}
	weeks := float64(s.CycleDays()) / 7
	if perCycle == 0 || weeks <= 0 {
		return 0, perCycle
	}
	return int(math.Ceil(float64(perCycle)/weeks - 1e-9)), perCycle
}

// sameGroup: dos revisiones a menos de minDays cuentan como una (con 0, solo el mismo día).
func sameGroup(start, d Date, minDays int) bool {
	gap := daysBetween(start, d)
	if minDays <= 0 {
		return gap == 0
	}
	return gap < minDays
}

// ComputeKenfixPlan calcula, a partir del catálogo y de todas las revisiones:
//
//   - qué revisiones cuentan: solo OK y bloqueos; las que se cargan antes de
//     MinDaysBetweenReviews desde la primera de su grupo se unen y vale la
//     última (por fecha y, el mismo día, por la hora de carga);
//   - si a la habitación ya le tocaba cuando se revisó (WasDue);
//   - la vigencia de cada habitación, su próxima fecha y su lugar en el orden
//     de prioridad (KenfixPriorityLess);
//   - la meta de la semana.
func ComputeKenfixPlan(today Date, s KenfixSettings, rooms []KenfixRoom, reviews []KenfixReviewFact, openBlocks map[string]string) KenfixComputed {
	byRoom := map[string][]KenfixReviewFact{}
	for _, r := range reviews {
		byRoom[r.RoomID] = append(byRoom[r.RoomID], r)
	}
	out := KenfixComputed{Reviews: map[string]KenfixReviewFlags{}}
	weekStart := WeekStart(today)
	weekEnd := weekStart.AddDays(6)
	cycleStart := today.AddDays(-s.CycleDays())

	type rank struct {
		idx   int
		room  KenfixRoom
		ratio float64
	}
	var due []rank
	doneSet, earlySet := map[int]bool{}, map[int]bool{}

	sorted := append([]KenfixRoom(nil), rooms...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Number < sorted[j].Number })
	for _, room := range sorted {
		list := byRoom[room.ID]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Date != list[j].Date {
				return list[i].Date < list[j].Date
			}
			if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
				return list[i].CreatedAt.Before(list[j].CreatedAt)
			}
			return list[i].ID < list[j].ID
		})
		interval := s.IntervalDays(room.Frequency)
		window := s.AlertWindowDays(room.Frequency)

		// Grupos de revisiones que cuentan: el representante es la última.
		type group struct {
			start   Date
			members []KenfixReviewFact
		}
		var groups []group
		for _, r := range list {
			if !r.Status.Counts() {
				out.Reviews[r.ID] = KenfixReviewFlags{}
				continue
			}
			if n := len(groups); n > 0 && sameGroup(groups[n-1].start, r.Date, s.MinDaysBetweenReviews) {
				groups[n-1].members = append(groups[n-1].members, r)
				continue
			}
			groups = append(groups, group{start: r.Date, members: []KenfixReviewFact{r}})
		}
		var last *KenfixReviewFact
		plan := KenfixRoomPlan{Number: room.Number, Floor: Floor(room.Number), Frequency: clampFreq(room.Frequency),
			OutOfService: room.OutOfService, Notes: room.Notes}
		for gi, g := range groups {
			rep := g.members[len(g.members)-1]
			// le tocaba si no había una anterior o si el grupo empezó dentro de la ventana de alerta
			wasDue := gi == 0
			if gi > 0 {
				prev := groups[gi-1].members[len(groups[gi-1].members)-1]
				wasDue = g.start >= prev.Date.AddDays(interval-window)
			}
			repID := rep.ID
			for _, m := range g.members[:len(g.members)-1] {
				out.Reviews[m.ID] = KenfixReviewFlags{SupersededBy: &repID}
			}
			out.Reviews[rep.ID] = KenfixReviewFlags{CountsForPlan: true, WasDue: wasDue}
			if rep.Date > cycleStart {
				plan.ValidReviewsInCycle++
			}
			if !room.OutOfService && rep.Date >= weekStart && rep.Date <= weekEnd {
				plan.ReviewedThisWeek = true
				if wasDue {
					doneSet[room.Number] = true
				} else {
					earlySet[room.Number] = true
				}
			}
			r := rep
			last = &r
		}
		if id, ok := openBlocks[room.ID]; ok {
			plan.OpenBlockID = &id
		}
		ratio := math.Inf(1)
		switch {
		case room.OutOfService:
			plan.State = RoomOutOfService
		case last == nil:
			plan.State = RoomNeverChecked
		default:
			next := last.Date.AddDays(interval)
			alert := next.AddDays(-window)
			days := daysBetween(today, next)
			id, date, st := last.ID, last.Date, last.Status
			plan.LastReviewID, plan.LastReviewDate, plan.LastReviewStatus = &id, &date, &st
			plan.NextDueDate, plan.AlertFrom, plan.DaysToDue = &next, &alert, &days
			switch {
			case today > next:
				plan.State = RoomOverdue
			case today >= alert:
				plan.State = RoomDueSoon
			default:
				plan.State = RoomUpToDate
			}
			ratio = float64(daysBetween(last.Date, today)) / float64(max(interval, 1))
		}
		plan.Due = plan.State.Due()
		out.Rooms = append(out.Rooms, plan)
		if plan.Due {
			due = append(due, rank{idx: len(out.Rooms) - 1, room: room, ratio: ratio})
		}
	}

	sort.SliceStable(due, func(i, j int) bool {
		return KenfixPriorityLess(due[i].room, due[i].ratio, due[j].room, due[j].ratio)
	})
	for i, d := range due {
		n := i
		out.Rooms[d.idx].PriorityRank = &n
	}

	goal, perCycle := WeeklyGoal(s, rooms)
	out.Week = KenfixWeek{Start: weekStart, End: weekEnd, Goal: goal, ReviewsPerCycle: perCycle, ListSize: 3 * goal,
		DoneRooms: sortedKeys(doneSet), EarlyRooms: sortedKeys(earlySet)}
	out.Week.Done = len(out.Week.DoneRooms)
	return out
}

// KenfixPriorityLess es el orden de prioridad de las listas: primero las de
// más revisiones por ciclo (3×, 2×, 1×), dentro de cada grupo las de más
// noches de uso, después la más atrasada respecto de su propio intervalo
// (ratio = días desde la última revisión / intervalo; sin revisar = +Inf) y,
// al final, el número de habitación.
func KenfixPriorityLess(a KenfixRoom, aRatio float64, b KenfixRoom, bRatio float64) bool {
	if fa, fb := clampFreq(a.Frequency), clampFreq(b.Frequency); fa != fb {
		return fa > fb
	}
	ua, ub := -1, -1
	if a.UsageNights != nil {
		ua = *a.UsageNights
	}
	if b.UsageNights != nil {
		ub = *b.UsageNights
	}
	if ua != ub {
		return ua > ub
	}
	if aRatio != bRatio {
		return aRatio > bRatio
	}
	return a.Number < b.Number
}

func sortedKeys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// ── Inicio ──────────────────────────────────────────────────────────────────

// HomeKenfix es el resumen de Ken-Fix en Inicio.
type HomeKenfix struct {
	Rooms          int    `json:"rooms"`
	BlocksToday    []int  `json:"blocksToday"`    // habitaciones que se bloquean hoy
	BlocksTomorrow []int  `json:"blocksTomorrow"` // y mañana
	Released       bool   `json:"released"`       // ya pasó la hora de liberación de hoy
	ReleaseTime    string `json:"releaseTime"`
	WeekDone       int    `json:"weekDone"`
	WeekGoal       int    `json:"weekGoal"`
	Overdue        int    `json:"overdue"`
	OpenBlocks     int    `json:"openBlocks"`
}

// ClockMinutes: "12:30" → 750. Devuelve -1 si es inválida.
func ClockMinutes(s string) int {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

// ── Importador de la versión anterior ───────────────────────────────────────

// KenfixImportRequest es el respaldo JSON de la versión anterior de Ken-Fix.
// Es tolerante: números con cero inicial, campos faltantes, revisiones sin id.
type KenfixImportRequest struct {
	Rooms   []KenfixImportRoom   `json:"rooms"`
	Reviews []KenfixImportReview `json:"reviews"`
	Usage   map[string]int       `json:"usage"`
}

type KenfixImportRoom struct {
	Number       any   `json:"number"`
	Frequency    *int  `json:"frequency"`
	OutOfService *bool `json:"outOfService"`
}

type KenfixImportReview struct {
	ID            string        `json:"id"`
	Room          any           `json:"room"`
	Date          string        `json:"date"`
	Status        string        `json:"status"`
	BlockPriority *string       `json:"blockPriority"`
	BlockDate     *string       `json:"blockDate"`
	Details       string        `json:"details"`
	Checklist     []KenfixCheck `json:"checklist"`
}

type KenfixImportResult struct {
	DryRun          bool     `json:"dryRun"`
	RoomsAdded      int      `json:"roomsAdded"`
	RoomsUpdated    int      `json:"roomsUpdated"`
	ReviewsAdded    int      `json:"reviewsAdded"`
	ReviewsExisting int      `json:"reviewsExisting"`
	UsageApplied    int      `json:"usageApplied"`
	Warnings        []string `json:"warnings"`
}

// AnyRoomNumber interpreta un número de habitación que puede venir como
// número o como texto ("0205").
func AnyRoomNumber(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && ValidRoomNumber(int(x)) {
			return int(x), true
		}
	case int:
		return x, ValidRoomNumber(x)
	case string:
		n, ok := ParseRoomNumber(x)
		return n, ok && ValidRoomNumber(n)
	}
	return 0, false
}

// KenfixNotifyResult resume el aviso "se bloquean hoy" de un hotel.
type KenfixNotifyResult struct {
	HotelID string `json:"hotelId"`
	Sent    bool   `json:"sent"`
	Rooms   []int  `json:"rooms"`
	Reason  string `json:"reason,omitempty"`
}
