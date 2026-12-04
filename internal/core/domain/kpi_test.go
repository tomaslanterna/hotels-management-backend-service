package domain

import (
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func atp(s string) *time.Time { t := at(s); return &t }

func eq(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || *got != want {
		if got == nil {
			t.Fatalf("%s: nil, quería %v", name, want)
		}
		t.Fatalf("%s: %v, quería %v", name, *got, want)
	}
}

// Semana del 1 al 7 de junio (UTC), mirada el 8 al mediodía.
func kpiScenario() (KPIPeriod, KPIInput) {
	p := KPIPeriod{From: "2026-06-01", To: "2026-06-07", Loc: time.UTC}
	hab := func(id, place, ft string, prio Priority, created string) OrderFact {
		return OrderFact{ID: id, CreatedAt: at(created), Status: StatusPending, Priority: prio,
			SectorKey: "s-hab", Sector: "Habitación", Place: place, FailureTypeKey: ft, FailureType: ft}
	}
	a := hab("A", "101", "f-agua", PriorityHigh, "2026-06-01 10:00")
	a.Status, a.RespondedAt, a.ResolvedAt, a.RoomOutOfService = StatusResolved, atp("2026-06-01 10:30"), atp("2026-06-01 12:00"), true
	// misma falla en el mismo lugar 4 días después: repetida (y A no fue "sin reincidencia")
	b := hab("B", " 101 ", "F-AGUA", PriorityMedium, "2026-06-05 09:00")
	b.Status, b.RespondedAt, b.ResolvedAt = StatusResolved, atp("2026-06-05 11:00"), atp("2026-06-06 09:00")
	c := hab("C", "102", "f-luz", PriorityMedium, "2026-06-03 08:00")
	c.RoomOutOfService = true
	// abierta desde antes del período: cuenta en el pendiente
	d := OrderFact{ID: "D", CreatedAt: at("2026-05-20 00:00"), Status: StatusInProgress, Priority: PriorityLow,
		SectorKey: "s-cocina", Sector: "Cocina", FailureTypeKey: "f-gas", RespondedAt: atp("2026-05-21 00:00")}
	// rechazada: no cuenta en nada
	e := hab("E", "102", "f-luz", PriorityHigh, "2026-06-02 08:00")
	e.Status = StatusRejected
	// período anterior
	f := OrderFact{ID: "F", CreatedAt: at("2026-05-26 10:00"), Status: StatusResolved, Priority: PriorityLow,
		SectorKey: "s-bar", Place: "1", FailureTypeKey: "f-agua", ResolvedAt: atp("2026-05-26 20:00")}

	routines := map[Date]RoutineDay{}
	for d := Date("2026-06-01"); d <= "2026-06-07"; d = d.AddDays(1) {
		routines[d] = RoutineDay{Expected: 4, Done: 3}
	}
	routines["2026-06-01"] = RoutineDay{Expected: 4, Done: 5} // nunca más del 100 % en un día
	return p, KPIInput{Facts: []OrderFact{a, b, c, d, e, f}, Routines: routines, Rooms: 10, Now: at("2026-06-08 12:00")}
}

func TestComputeKPIs(t *testing.T) {
	p, in := kpiScenario()
	r := ComputeKPIs(p, in)
	v := r.Current

	if v.Created != 3 || v.Resolved != 2 || v.Backlog != 2 {
		t.Fatalf("creadas/resueltas/pendientes: %d %d %d", v.Created, v.Resolved, v.Backlog)
	}
	eq(t, "antigüedad del pendiente", v.BacklogAvgAgeHours, 284) // (112 h + 456 h) / 2
	eq(t, "respuesta", v.ResponseMedianMinutes, 75)
	eq(t, "MTTR mediana", v.MTTRMedianMinutes, 780)
	eq(t, "MTTR p90", v.MTTRP90Minutes, 1440)
	eq(t, "en término", v.OnTimeRate, 100)
	eq(t, "repetidas", v.RepeatRate, 33.3)
	eq(t, "veces por problema", v.RepeatsPerProblem, 2)
	eq(t, "sin reincidencia", v.FirstTimeFixRate, 50)
	if v.OOORoomHours != 114 {
		t.Fatalf("horas-habitación: %v", v.OOORoomHours)
	}
	eq(t, "% fuera de servicio", v.OOOPercent, 6.79) // 114 / (10 × 168)
	eq(t, "rutinas", v.RoutineCompliance, 78.6)      // (4 + 6×3) / 28

	if r.PrevFrom != "2026-05-25" || r.PrevTo != "2026-05-31" {
		t.Fatalf("período anterior: %s a %s", r.PrevFrom, r.PrevTo)
	}
	if r.Previous.Created != 1 || r.Previous.Resolved != 1 || r.Previous.Backlog != 1 || r.Previous.RoutineCompliance != nil {
		t.Fatalf("anterior: %+v", r.Previous)
	}

	if r.Granularity != "day" || len(r.Series) != 7 {
		t.Fatalf("serie: %s %d", r.Granularity, len(r.Series))
	}
	if s := r.Series[4]; s.From != "2026-06-05" || s.Created != 1 || s.Resolved != 0 {
		t.Fatalf("5 de junio: %+v", s)
	}
	if s := r.Series[5]; s.Resolved != 1 || *s.MTTRMedianMinutes != 1440 {
		t.Fatalf("6 de junio: %+v", s)
	}

	if len(r.Recurring) != 1 || r.Recurring[0].Count != 2 || r.Recurring[0].Open != 0 || r.Recurring[0].Place != " 101 " ||
		!r.Recurring[0].LastAt.Equal(at("2026-06-05 09:00")) {
		t.Fatalf("recurrentes: %+v", r.Recurring)
	}

	if len(r.ByPriority) != 3 {
		t.Fatalf("prioridades: %+v", r.ByPriority)
	}
	high, med, low := r.ByPriority[0], r.ByPriority[1], r.ByPriority[2]
	if high.Priority != PriorityHigh || high.TargetMinutes != 240 || high.Created != 1 || high.Resolved != 1 || high.OnTime != 1 {
		t.Fatalf("alta: %+v", high)
	}
	if med.Created != 2 || med.Resolved != 1 || med.OnTime != 1 || *med.ResponseMedianMinutes != 120 {
		t.Fatalf("media: %+v", med)
	}
	if low.Created != 0 || low.OnTimeRate != nil || low.MTTRMedianMinutes != nil {
		t.Fatalf("baja: %+v", low)
	}
}

func TestComputeKPIsEmpty(t *testing.T) {
	p := KPIPeriod{From: "2026-06-01", To: "2026-06-07", Loc: time.UTC}
	r := ComputeKPIs(p, KPIInput{Now: at("2026-06-08 12:00")})
	v := r.Current
	if v.Created != 0 || v.MTTRMedianMinutes != nil || v.RepeatRate != nil || v.OOOPercent != nil || v.RoutineCompliance != nil {
		t.Fatalf("sin datos: %+v", v)
	}
	if r.Recurring == nil || r.Series == nil {
		t.Fatal("las listas van vacías, no null")
	}
}

// Si la habitación está bloqueada por dos órdenes a la vez, las horas se cuentan una vez.
func TestOOOOverlap(t *testing.T) {
	p := KPIPeriod{From: "2026-06-01", To: "2026-06-01", Loc: time.UTC}
	o := func(id, from, to string) OrderFact {
		return OrderFact{ID: id, CreatedAt: at(from), Status: StatusResolved, ResolvedAt: atp(to), SectorKey: "hab", Place: "7",
			FailureTypeKey: id, RoomOutOfService: true}
	}
	r := ComputeKPIs(p, KPIInput{Rooms: 2, Now: at("2026-06-03 00:00"), Facts: []OrderFact{
		o("a", "2026-06-01 00:00", "2026-06-01 06:00"),
		o("b", "2026-06-01 03:00", "2026-06-01 12:00"),
		o("c", "2026-05-31 20:00", "2026-06-01 01:00"), // empieza antes: se recorta
	}})
	if r.Current.OOORoomHours != 12 {
		t.Fatalf("horas: %v", r.Current.OOORoomHours)
	}
	eq(t, "%", r.Current.OOOPercent, 25) // 12 / (2 × 24)
}

// Una orden todavía abierta bloquea la habitación hasta ahora (no hasta el final del período).
func TestOOOOpenUntilNow(t *testing.T) {
	p := KPIPeriod{From: "2026-06-01", To: "2026-06-07", Loc: time.UTC}
	r := ComputeKPIs(p, KPIInput{Rooms: 1, Now: at("2026-06-02 00:00"), Facts: []OrderFact{
		{ID: "x", CreatedAt: at("2026-06-01 12:00"), Status: StatusPending, SectorKey: "hab", Place: "1", RoomOutOfService: true},
	}})
	if r.Current.OOORoomHours != 12 {
		t.Fatalf("horas: %v", r.Current.OOORoomHours)
	}
	eq(t, "%", r.Current.OOOPercent, 50) // 12 de las 24 horas que pasaron
}

func TestKPIPeriodBuckets(t *testing.T) {
	month := KPIPeriod{From: "2026-05-09", To: "2026-06-07", Loc: time.UTC}
	b := month.Buckets()
	if month.Granularity() != "week" || len(b) != 5 || b[0].From != "2026-05-09" || b[0].To != "2026-05-10" ||
		b[4].From != "2026-06-01" || b[4].To != "2026-06-07" {
		t.Fatalf("semanas: %+v", b)
	}
	long := KPIPeriod{From: "2026-01-15", To: "2026-05-10", Loc: time.UTC}
	b = long.Buckets()
	if long.Granularity() != "month" || len(b) != 5 || b[0].To != "2026-01-31" || b[1].From != "2026-02-01" || b[4].To != "2026-05-10" {
		t.Fatalf("meses: %+v", b)
	}
	dec := KPIPeriod{From: "2025-12-20", To: "2026-03-31", Loc: time.UTC}
	if b = dec.Buckets(); b[0].To != "2025-12-31" || b[1].From != "2026-01-01" {
		t.Fatalf("cambio de año: %+v", b)
	}
	if prev := month.Previous(); prev.From != "2026-04-09" || prev.To != "2026-05-08" {
		t.Fatalf("anterior: %+v", prev)
	}
}

func TestNewKPIPeriod(t *testing.T) {
	from, to := Date("2026-01-01"), Date("2026-12-31")
	if _, err := NewKPIPeriod(TimeRange{FromDate: &from, ToDate: &to}, time.UTC); err != nil {
		t.Fatalf("un año: %v", err)
	}
	to2 := Date("2027-01-02")
	if _, err := NewKPIPeriod(TimeRange{FromDate: &from, ToDate: &to2}, time.UTC); err == nil {
		t.Fatal("más de 366 días debería fallar")
	}
	if _, err := NewKPIPeriod(TimeRange{}, time.UTC); err == nil {
		t.Fatal("sin período debería fallar")
	}
}
