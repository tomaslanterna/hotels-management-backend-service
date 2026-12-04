package domain

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Indicadores de mantenimiento (GET /v1/reports/kpis). Todo se calcula desde
// las órdenes (y los controles, para el cumplimiento de rutinas): no se guarda
// nada derivado. Las órdenes rechazadas o canceladas no cuentan en ningún
// indicador.

const (
	// RepeatWindow: una falla del mismo tipo en el mismo lugar dentro de esta
	// ventana cuenta como repetida (o como reincidencia después de resolverla).
	RepeatWindow = 30 * 24 * time.Hour
	// KPIMaxDays es el período más largo que se puede pedir.
	KPIMaxDays = 366
	// KPIMaxFacts limita las órdenes que se leen para un reporte.
	KPIMaxFacts = 20000
	// KPIRecurringTop es cuántas fallas recurrentes se devuelven.
	KPIRecurringTop = 10
)

// ResolutionTargets: tiempo objetivo de resolución por prioridad.
var ResolutionTargets = map[Priority]time.Duration{
	PriorityHigh:   4 * time.Hour,
	PriorityMedium: 24 * time.Hour,
	PriorityLow:    72 * time.Hour,
}

var kpiPriorities = []Priority{PriorityHigh, PriorityMedium, PriorityLow}

// OrderFact es lo que hace falta de una orden para los indicadores.
// SectorKey y FailureTypeKey son el id del catálogo o, en órdenes viejas, el
// nombre; con Place forman el "problema" (mismo tipo de falla en el mismo lugar).
type OrderFact struct {
	ID               string
	CreatedAt        time.Time
	Status           OrderStatus
	Priority         Priority
	SectorKey        string
	Sector           string
	Place            string
	FailureTypeKey   string
	FailureType      string
	RespondedAt      *time.Time // primer paso a «En proceso» o «Resuelta»
	ResolvedAt       *time.Time
	RoomOutOfService bool
}

func normKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func (f OrderFact) roomKey() string    { return normKey(f.SectorKey) + "|" + normKey(f.Place) }
func (f OrderFact) problemKey() string { return f.roomKey() + "|" + normKey(f.FailureTypeKey) }

// resolvedAt devuelve el momento de resolución solo si la orden sigue resuelta.
func (f OrderFact) resolvedAt() *time.Time {
	if f.Status != StatusResolved || f.ResolvedAt == nil || f.ResolvedAt.Before(f.CreatedAt) {
		return nil
	}
	return f.ResolvedAt
}

// RoutineDay: rutinas esperadas y hechas en un día del hotel.
type RoutineDay struct {
	Expected, Done int
}

// KPIValues son los indicadores de un período. Los punteros son null cuando no
// hay datos para calcularlos (por ejemplo, ninguna orden resuelta).
type KPIValues struct {
	Created               int      `json:"created"`
	Resolved              int      `json:"resolved"`
	Backlog               int      `json:"backlog"`
	BacklogAvgAgeHours    *float64 `json:"backlogAvgAgeHours"`
	ResponseMedianMinutes *float64 `json:"responseMedianMinutes"`
	MTTRMedianMinutes     *float64 `json:"mttrMedianMinutes"`
	MTTRP90Minutes        *float64 `json:"mttrP90Minutes"`
	OnTimeRate            *float64 `json:"onTimeRate"`
	RepeatRate            *float64 `json:"repeatRate"`
	RepeatsPerProblem     *float64 `json:"repeatsPerProblem"`
	FirstTimeFixRate      *float64 `json:"firstTimeFixRate"`
	OOOPercent            *float64 `json:"oooPercent"`
	OOORoomHours          float64  `json:"oooRoomHours"`
	RoutineCompliance     *float64 `json:"routineCompliance"`
}

// KPIBucket es un punto de la serie (un día, una semana o un mes).
type KPIBucket struct {
	From Date `json:"from"`
	To   Date `json:"to"`
	KPIValues
}

type KPIPriority struct {
	Priority              Priority `json:"priority"`
	TargetMinutes         int      `json:"targetMinutes"`
	Created               int      `json:"created"`
	Resolved              int      `json:"resolved"`
	OnTime                int      `json:"onTime"`
	OnTimeRate            *float64 `json:"onTimeRate"`
	ResponseMedianMinutes *float64 `json:"responseMedianMinutes"`
	MTTRMedianMinutes     *float64 `json:"mttrMedianMinutes"`
}

// RecurringProblem: la misma falla en el mismo lugar, 2 o más veces en el
// período con menos de 30 días entre una y otra.
type RecurringProblem struct {
	Sector      string    `json:"sector"`
	Place       string    `json:"place"`
	FailureType string    `json:"failureType"`
	Count       int       `json:"count"`
	Open        int       `json:"open"`
	LastAt      time.Time `json:"lastAt"`
}

type KPIReport struct {
	From        Date               `json:"from"`
	To          Date               `json:"to"`
	PrevFrom    Date               `json:"prevFrom"`
	PrevTo      Date               `json:"prevTo"`
	Granularity string             `json:"granularity"` // day, week o month
	Rooms       int                `json:"rooms"`
	Current     KPIValues          `json:"current"`
	Previous    KPIValues          `json:"previous"`
	Series      []KPIBucket        `json:"series"`
	ByPriority  []KPIPriority      `json:"byPriority"`
	Recurring   []RecurringProblem `json:"recurring"`
	// Truncated: el hotel tiene más órdenes de las que se leen (KPIMaxFacts).
	Truncated bool `json:"truncated"`
}

// KPIPeriod son las fechas locales del período (inclusive) y la zona del hotel.
type KPIPeriod struct {
	From, To Date
	Loc      *time.Location
}

func (p KPIPeriod) midnight(d Date) time.Time {
	t := d.Time()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, p.Loc)
}

// Start y End son el período en instantes: [Start, End).
func (p KPIPeriod) Start() time.Time { return p.midnight(p.From) }
func (p KPIPeriod) End() time.Time   { return p.midnight(p.To.AddDays(1)) }

// Days es la cantidad de días del período.
func (p KPIPeriod) Days() int {
	return int(math.Round(p.To.Time().Sub(p.From.Time()).Hours()/24)) + 1
}

// Previous es el período de la misma duración inmediatamente anterior.
func (p KPIPeriod) Previous() KPIPeriod {
	n := p.Days()
	return KPIPeriod{From: p.From.AddDays(-n), To: p.From.AddDays(-1), Loc: p.Loc}
}

// NewKPIPeriod valida el período pedido (tiene que tener inicio y no pasar de KPIMaxDays).
func NewKPIPeriod(r TimeRange, loc *time.Location) (KPIPeriod, error) {
	if r.FromDate == nil || r.ToDate == nil {
		return KPIPeriod{}, FieldError("from", "elegí un período: semana, mes o fechas puntuales")
	}
	p := KPIPeriod{From: *r.FromDate, To: *r.ToDate, Loc: loc}
	if p.Days() > KPIMaxDays {
		return KPIPeriod{}, FieldError("from", "el período puede tener como máximo 366 días")
	}
	return p, nil
}

// Granularity: por día hasta 2 semanas, por semana hasta 3 meses y por mes después.
func (p KPIPeriod) Granularity() string {
	switch n := p.Days(); {
	case n <= 14:
		return "day"
	case n <= 92:
		return "week"
	}
	return "month"
}

// Buckets parte el período según la granularidad. Las semanas se cuentan
// desde el final (la primera puede quedar más corta) para que la última
// semana siempre esté completa.
func (p KPIPeriod) Buckets() []KPIPeriod {
	var out []KPIPeriod
	switch p.Granularity() {
	case "day":
		for d := p.From; d <= p.To; d = d.AddDays(1) {
			out = append(out, KPIPeriod{From: d, To: d, Loc: p.Loc})
		}
	case "week":
		for to := p.To; to >= p.From; to = to.AddDays(-7) {
			from := to.AddDays(-6)
			if from < p.From {
				from = p.From
			}
			out = append([]KPIPeriod{{From: from, To: to, Loc: p.Loc}}, out...)
		}
	default:
		for from := p.From; from <= p.To; {
			t := from.Time()
			to := DateOf(time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1))
			if to > p.To {
				to = p.To
			}
			out = append(out, KPIPeriod{From: from, To: to, Loc: p.Loc})
			from = to.AddDays(1)
		}
	}
	return out
}

// KPIInput son los datos para calcular el reporte.
type KPIInput struct {
	Facts     []OrderFact
	Routines  map[Date]RoutineDay
	Rooms     int
	Now       time.Time
	Truncated bool
}

// ComputeKPIs arma el reporte del período: valores, comparación con el período
// anterior, serie, detalle por prioridad y fallas recurrentes.
func ComputeKPIs(p KPIPeriod, in KPIInput) KPIReport {
	c := newKPICalc(in)
	prev := p.Previous()
	out := KPIReport{
		From: p.From, To: p.To, PrevFrom: prev.From, PrevTo: prev.To, Granularity: p.Granularity(), Rooms: in.Rooms,
		Current: c.values(p), Previous: c.values(prev), Series: []KPIBucket{}, Truncated: in.Truncated,
	}
	for _, b := range p.Buckets() {
		out.Series = append(out.Series, KPIBucket{From: b.From, To: b.To, KPIValues: c.values(b)})
	}
	out.ByPriority = c.byPriority(p)
	out.Recurring = c.recurring(p)
	return out
}

type kpiCalc struct {
	in        KPIInput
	byProblem map[string][]*OrderFact // ordenadas por fecha de creación
}

func newKPICalc(in KPIInput) *kpiCalc {
	c := &kpiCalc{in: in, byProblem: map[string][]*OrderFact{}}
	for i := range in.Facts {
		f := &in.Facts[i]
		if f.Status == StatusRejected {
			continue
		}
		k := f.problemKey()
		c.byProblem[k] = append(c.byProblem[k], f)
	}
	for _, l := range c.byProblem {
		sort.Slice(l, func(a, b int) bool { return l[a].CreatedAt.Before(l[b].CreatedAt) })
	}
	return c
}

func within(t, from, to time.Time) bool { return !t.Before(from) && t.Before(to) }

// end es el final efectivo del período: nunca después de ahora.
func (c *kpiCalc) end(p KPIPeriod) time.Time {
	if e := p.End(); e.Before(c.in.Now) {
		return e
	}
	return c.in.Now
}

func (c *kpiCalc) each(fn func(f *OrderFact)) {
	for _, l := range c.byProblem {
		for _, f := range l {
			fn(f)
		}
	}
}

// isRepeat: hubo otra orden del mismo problema en los 30 días anteriores.
func (c *kpiCalc) isRepeat(f *OrderFact) bool {
	for _, g := range c.byProblem[f.problemKey()] {
		if g.ID != f.ID && g.CreatedAt.Before(f.CreatedAt) && f.CreatedAt.Sub(g.CreatedAt) <= RepeatWindow {
			return true
		}
	}
	return false
}

// reopened: después de resolverla volvió a aparecer el mismo problema en 30 días.
func (c *kpiCalc) reopened(f *OrderFact, resolved time.Time) bool {
	for _, g := range c.byProblem[f.problemKey()] {
		if g.ID != f.ID && g.CreatedAt.After(resolved) && g.CreatedAt.Sub(resolved) <= RepeatWindow && !g.CreatedAt.After(c.in.Now) {
			return true
		}
	}
	return false
}

func (c *kpiCalc) values(p KPIPeriod) KPIValues {
	start, end := p.Start(), c.end(p)
	var v KPIValues
	var response, mttr, ages []float64
	var repeats, onTime, onTimeTotal, ftf int
	groups := map[string][2]int{} // problema → (órdenes, repetidas)
	c.each(func(f *OrderFact) {
		if within(f.CreatedAt, start, p.End()) {
			v.Created++
			if f.RespondedAt != nil && !f.RespondedAt.Before(f.CreatedAt) {
				response = append(response, f.RespondedAt.Sub(f.CreatedAt).Minutes())
			}
			g := groups[f.problemKey()]
			g[0]++
			if c.isRepeat(f) {
				repeats++
				g[1]++
			}
			groups[f.problemKey()] = g
		}
		r := f.resolvedAt()
		if r != nil && within(*r, start, p.End()) {
			v.Resolved++
			d := r.Sub(f.CreatedAt)
			mttr = append(mttr, d.Minutes())
			if target, ok := ResolutionTargets[f.Priority]; ok {
				onTimeTotal++
				if d <= target {
					onTime++
				}
			}
			if !c.reopened(f, *r) {
				ftf++
			}
		}
		if f.CreatedAt.Before(end) && (r == nil || !r.Before(end)) {
			v.Backlog++
			ages = append(ages, end.Sub(f.CreatedAt).Hours())
		}
	})
	v.BacklogAvgAgeHours = round1(mean(ages))
	v.ResponseMedianMinutes = round0(percentile(response, 50))
	v.MTTRMedianMinutes = round0(percentile(mttr, 50))
	v.MTTRP90Minutes = round0(percentile(mttr, 90))
	v.OnTimeRate = rate(onTime, onTimeTotal)
	v.RepeatRate = rate(repeats, v.Created)
	v.FirstTimeFixRate = rate(ftf, v.Resolved)
	var probs, inProbs int
	for _, g := range groups {
		if g[0] >= 2 && g[1] > 0 {
			probs++
			inProbs += g[0]
		}
	}
	if probs > 0 {
		x := float64(inProbs) / float64(probs)
		v.RepeatsPerProblem = round1(&x)
	}
	v.OOORoomHours, v.OOOPercent = c.ooo(start, end)
	v.RoutineCompliance = c.routines(p, end)
	return v
}

// ooo: horas-habitación bloqueadas por órdenes con la habitación fuera de
// servicio, y el % sobre (habitaciones × horas del período). Si dos órdenes
// bloquean la misma habitación a la vez, las horas se cuentan una sola vez.
func (c *kpiCalc) ooo(start, end time.Time) (float64, *float64) {
	type span struct{ a, b time.Time }
	rooms := map[string][]span{}
	c.each(func(f *OrderFact) {
		if !f.RoomOutOfService {
			return
		}
		a, b := f.CreatedAt, c.in.Now
		if r := f.resolvedAt(); r != nil {
			b = *r
		}
		if a.Before(start) {
			a = start
		}
		if b.After(end) {
			b = end
		}
		if a.Before(b) {
			rooms[f.roomKey()] = append(rooms[f.roomKey()], span{a, b})
		}
	})
	var hours float64
	for _, l := range rooms {
		sort.Slice(l, func(i, j int) bool { return l[i].a.Before(l[j].a) })
		cur := l[0]
		for _, s := range l[1:] {
			if !s.a.After(cur.b) {
				if s.b.After(cur.b) {
					cur.b = s.b
				}
				continue
			}
			hours += cur.b.Sub(cur.a).Hours()
			cur = s
		}
		hours += cur.b.Sub(cur.a).Hours()
	}
	hours = math.Round(hours*10) / 10
	total := end.Sub(start).Hours() * float64(c.in.Rooms)
	if c.in.Rooms <= 0 || total <= 0 {
		return hours, nil
	}
	pct := hours * 100 / total
	return hours, round2(&pct)
}

// routines: % de rutinas hechas sobre las esperadas en los días del período
// que ya empezaron.
func (c *kpiCalc) routines(p KPIPeriod, end time.Time) *float64 {
	var exp, done int
	for d := p.From; d <= p.To && p.midnight(d).Before(end); d = d.AddDays(1) {
		r := c.in.Routines[d]
		exp += r.Expected
		done += min(r.Done, r.Expected)
	}
	return rate(done, exp)
}

func (c *kpiCalc) byPriority(p KPIPeriod) []KPIPriority {
	start, stop := p.Start(), p.End()
	out := make([]KPIPriority, 0, len(kpiPriorities))
	for _, pr := range kpiPriorities {
		row := KPIPriority{Priority: pr, TargetMinutes: int(ResolutionTargets[pr].Minutes())}
		var response, mttr []float64
		c.each(func(f *OrderFact) {
			if f.Priority != pr {
				return
			}
			if within(f.CreatedAt, start, stop) {
				row.Created++
				if f.RespondedAt != nil && !f.RespondedAt.Before(f.CreatedAt) {
					response = append(response, f.RespondedAt.Sub(f.CreatedAt).Minutes())
				}
			}
			if r := f.resolvedAt(); r != nil && within(*r, start, stop) {
				row.Resolved++
				d := r.Sub(f.CreatedAt)
				mttr = append(mttr, d.Minutes())
				if d <= ResolutionTargets[pr] {
					row.OnTime++
				}
			}
		})
		row.OnTimeRate = rate(row.OnTime, row.Resolved)
		row.ResponseMedianMinutes = round0(percentile(response, 50))
		row.MTTRMedianMinutes = round0(percentile(mttr, 50))
		out = append(out, row)
	}
	return out
}

func (c *kpiCalc) recurring(p KPIPeriod) []RecurringProblem {
	start, stop := p.Start(), p.End()
	out := []RecurringProblem{}
	for _, l := range c.byProblem {
		var rp RecurringProblem
		repeated := false
		for _, f := range l {
			if !within(f.CreatedAt, start, stop) {
				continue
			}
			rp.Count++
			if f.resolvedAt() == nil {
				rp.Open++
			}
			if f.CreatedAt.After(rp.LastAt) {
				rp.LastAt = f.CreatedAt
				rp.Sector, rp.Place, rp.FailureType = f.Sector, f.Place, f.FailureType
			}
			if c.isRepeat(f) {
				repeated = true
			}
		}
		if rp.Count >= 2 && repeated {
			out = append(out, rp)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].LastAt.After(out[j].LastAt)
	})
	if len(out) > KPIRecurringTop {
		out = out[:KPIRecurringTop]
	}
	return out
}

// percentile por el método del rango más cercano; nil si no hay datos.
func percentile(v []float64, p float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if p == 50 {
		m := s[len(s)/2]
		if len(s)%2 == 0 {
			m = (s[len(s)/2-1] + s[len(s)/2]) / 2
		}
		return &m
	}
	i := int(math.Ceil(p/100*float64(len(s)))) - 1
	if i < 0 {
		i = 0
	}
	return &s[i]
}

func mean(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	var sum float64
	for _, x := range v {
		sum += x
	}
	m := sum / float64(len(v))
	return &m
}

func rate(part, total int) *float64 {
	if total == 0 {
		return nil
	}
	r := float64(part) * 100 / float64(total)
	return round1(&r)
}

func roundTo(v *float64, digits float64) *float64 {
	if v == nil {
		return nil
	}
	f := math.Pow(10, digits)
	r := math.Round(*v*f) / f
	return &r
}

func round0(v *float64) *float64 { return roundTo(v, 0) }
func round1(v *float64) *float64 { return roundTo(v, 1) }
func round2(v *float64) *float64 { return roundTo(v, 2) }
