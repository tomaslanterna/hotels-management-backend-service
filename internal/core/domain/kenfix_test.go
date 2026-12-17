package domain

import (
	"testing"
	"time"
)

func kroom(id string, n, freq int, usage *int) KenfixRoom {
	return KenfixRoom{ID: id, Number: n, Frequency: freq, UsageNights: usage}
}

func kfact(id, room string, d Date, st KenfixStatus) KenfixReviewFact {
	return KenfixReviewFact{ID: id, RoomID: room, Date: d, Status: st, CreatedAt: d.Time()}
}

func intp(v int) *int { return &v }

func planByNumber(c KenfixComputed) map[int]KenfixRoomPlan {
	m := map[int]KenfixRoomPlan{}
	for _, r := range c.Rooms {
		m[r.Number] = r
	}
	return m
}

func TestKenfixIntervals(t *testing.T) {
	s := DefaultKenfixSettings()
	for freq, want := range map[int][2]int{3: {60, 10}, 2: {90, 15}, 1: {180, 30}} {
		if got := s.IntervalDays(freq); got != want[0] {
			t.Errorf("intervalo %d×: %d", freq, got)
		}
		if got := s.AlertWindowDays(freq); got != want[1] {
			t.Errorf("ventana %d×: %d", freq, got)
		}
	}
}

func TestKenfixWeeklyGoalPilot(t *testing.T) {
	var rooms []KenfixRoom
	for i := 0; i < 14; i++ {
		rooms = append(rooms, kroom("", 100+i, 3, nil))
	}
	for i := 0; i < 23; i++ {
		rooms = append(rooms, kroom("", 200+i, 2, nil))
	}
	for i := 0; i < 55; i++ {
		rooms = append(rooms, kroom("", 300+i, 1, nil))
	}
	goal, per := WeeklyGoal(DefaultKenfixSettings(), rooms)
	if per != 143 || goal != 6 {
		t.Fatalf("meta: %d por ciclo, %d por semana", per, goal)
	}
	// fuera de servicio no cuenta; cambiar frecuencias la recalcula
	rooms[0].OutOfService = true
	rooms[1].Frequency = 1
	if _, per := WeeklyGoal(DefaultKenfixSettings(), rooms); per != 138 {
		t.Fatalf("recalculada: %d", per)
	}
}

func TestKenfixWeekStart(t *testing.T) {
	for d, want := range map[Date]Date{"2026-12-16": "2026-12-14", "2026-12-14": "2026-12-14", "2026-12-20": "2026-12-14", "2026-12-21": "2026-12-21"} {
		if got := WeekStart(d); got != want {
			t.Errorf("%s: %s", d, got)
		}
	}
}

func TestComputeKenfixPlan(t *testing.T) {
	today := Date("2026-12-16") // miércoles; la semana empieza el lunes 14
	s := DefaultKenfixSettings()
	rooms := []KenfixRoom{
		kroom("r1006", 1006, 3, nil),
		kroom("r203", 203, 2, nil),
		kroom("r910", 910, 3, nil),
		kroom("r501", 501, 1, nil),
		{ID: "r305", Number: 305, Frequency: 1, OutOfService: true},
		kroom("r1004", 1004, 3, intp(300)),
		kroom("r708", 708, 3, nil),
		kroom("r806", 806, 3, nil),
		kroom("r810", 810, 3, nil),
	}
	reviews := []KenfixReviewFact{
		kfact("a", "r1006", "2026-10-01", KenfixOK), // +60 = 30/11: vencida hace 16 días
		kfact("b", "r203", "2026-11-20", KenfixOK),  // al día
		kfact("c", "r501", "2026-07-01", KenfixOK),  // +180 = 28/12, alerta desde 28/11: le toca pronto
		kfact("d", "r1004", "2026-10-10", KenfixOK), // vencida
		kfact("e", "r708", "2026-12-01", KenfixOK),  // reemplazada por f (9 días)
		kfact("f", "r708", "2026-12-10", KenfixBlockPending),
		kfact("g", "r708", "2026-12-15", KenfixOccupied),      // no cuenta
		kfact("h", "r806", "2026-10-14", KenfixOK),            // primera
		kfact("i", "r806", "2026-12-15", KenfixOK),            // le tocaba: cuenta para la meta
		kfact("j", "r810", "2026-11-30", KenfixOK),            //
		kfact("k", "r810", "2026-12-15", KenfixOK),            // 15 días después: válida pero antes de tiempo
		kfact("l", "r910", "2026-12-15", KenfixPendingReview), // no cuenta: sigue sin revisar
	}
	c := ComputeKenfixPlan(today, s, rooms, reviews, map[string]string{"r708": "blk-1"})
	p := planByNumber(c)

	check := func(n int, st KenfixRoomState, due bool) {
		t.Helper()
		if p[n].State != st || p[n].Due != due {
			t.Errorf("%d: %s (due %v)", n, p[n].State, p[n].Due)
		}
	}
	check(1006, RoomOverdue, true)
	check(203, RoomUpToDate, false)
	check(910, RoomNeverChecked, true)
	check(501, RoomDueSoon, true)
	check(305, RoomOutOfService, false)
	check(1004, RoomOverdue, true)
	check(708, RoomUpToDate, false)
	check(806, RoomUpToDate, false)
	check(810, RoomUpToDate, false)

	if d := p[1006].DaysToDue; d == nil || *d != -16 || *p[1006].NextDueDate != "2026-11-30" {
		t.Errorf("1006: %v %v", d, p[1006].NextDueDate)
	}
	if *p[501].AlertFrom != "2026-11-28" {
		t.Errorf("501 alerta: %s", *p[501].AlertFrom)
	}
	if p[708].LastReviewID == nil || *p[708].LastReviewID != "f" || *p[708].LastReviewStatus != KenfixBlockPending {
		t.Errorf("708 última: %+v", p[708])
	}
	if p[708].OpenBlockID == nil || *p[708].OpenBlockID != "blk-1" {
		t.Error("708: bloqueo abierto")
	}
	if p[1006].Floor != 10 || p[203].Floor != 2 {
		t.Error("pisos")
	}

	// regla de 14 días
	if f := c.Reviews["e"]; f.CountsForPlan || f.SupersededBy == nil || *f.SupersededBy != "f" {
		t.Errorf("e: %+v", f)
	}
	if f := c.Reviews["f"]; !f.CountsForPlan || !f.WasDue {
		t.Errorf("f: %+v", f)
	}
	if f := c.Reviews["g"]; f.CountsForPlan || f.SupersededBy != nil {
		t.Errorf("ocupada: %+v", f)
	}
	if f := c.Reviews["k"]; !f.CountsForPlan || f.WasDue {
		t.Errorf("antes de tiempo: %+v", f)
	}
	if f := c.Reviews["i"]; !f.CountsForPlan || !f.WasDue {
		t.Errorf("le tocaba: %+v", f)
	}

	// orden: grupo 3× (por uso: 1004; sin uso: 910 sin revisar antes que 1006), después 1×
	order := map[int]int{1004: 0, 910: 1, 1006: 2, 501: 3}
	for n, want := range order {
		if p[n].PriorityRank == nil || *p[n].PriorityRank != want {
			t.Errorf("rango %d: %v", n, p[n].PriorityRank)
		}
	}
	for _, n := range []int{203, 305, 708} {
		if p[n].PriorityRank != nil {
			t.Errorf("%d no debería tener rango", n)
		}
	}

	// semana: 806 le tocaba; 810 fue antes de tiempo
	w := c.Week
	if w.Start != "2026-12-14" || w.End != "2026-12-20" || w.Done != 1 || len(w.DoneRooms) != 1 || w.DoneRooms[0] != 806 ||
		len(w.EarlyRooms) != 1 || w.EarlyRooms[0] != 810 {
		t.Errorf("semana: %+v", w)
	}
	// 3+2+3+1+3+3+3+3 = 21 revisiones por ciclo → 1 por semana; lista = 3
	if w.ReviewsPerCycle != 21 || w.Goal != 1 || w.ListSize != 3 {
		t.Errorf("meta: %+v", w)
	}
	if p[806].ValidReviewsInCycle != 2 || p[1006].ValidReviewsInCycle != 1 || p[910].ValidReviewsInCycle != 0 {
		t.Errorf("cobertura: %d %d %d", p[806].ValidReviewsInCycle, p[1006].ValidReviewsInCycle, p[910].ValidReviewsInCycle)
	}
}

func TestKenfixPriorityTieBreaks(t *testing.T) {
	a := kroom("", 301, 2, intp(100))
	b := kroom("", 302, 2, intp(100))
	if !KenfixPriorityLess(a, 1.2, b, 1.0) || KenfixPriorityLess(b, 1.0, a, 1.2) {
		t.Error("más atrasada primero")
	}
	if !KenfixPriorityLess(a, 1.0, b, 1.0) {
		t.Error("desempate por número")
	}
	c := kroom("", 999, 1, intp(1000))
	if !KenfixPriorityLess(a, 0, c, 9) {
		t.Error("2× antes que 1×, aunque tenga más uso")
	}
}

func TestKenfixSameDayMergeWithZeroMinDays(t *testing.T) {
	s := DefaultKenfixSettings()
	s.MinDaysBetweenReviews = 0
	rooms := []KenfixRoom{kroom("r", 201, 1, nil)}
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	reviews := []KenfixReviewFact{
		{ID: "x", RoomID: "r", Date: "2026-12-01", Status: KenfixOK, CreatedAt: t0},
		{ID: "y", RoomID: "r", Date: "2026-12-01", Status: KenfixBlockImmediate, CreatedAt: t0.Add(time.Hour)},
		{ID: "z", RoomID: "r", Date: "2026-12-02", Status: KenfixOK, CreatedAt: t0.Add(24 * time.Hour)},
	}
	c := ComputeKenfixPlan("2026-12-16", s, rooms, reviews, nil)
	if c.Reviews["x"].CountsForPlan || !c.Reviews["y"].CountsForPlan || !c.Reviews["z"].CountsForPlan {
		t.Fatalf("flags: %+v", c.Reviews)
	}
	if *c.Rooms[0].LastReviewID != "z" {
		t.Fatal("la última válida es z")
	}
}

func TestValidateKenfixReview(t *testing.T) {
	today := Date("2026-12-16")
	ptr := func(s string) *string { return &s }
	base := KenfixReviewFields{Date: today, Status: KenfixOK, Checklist: []KenfixCheck{{Item: " Pintura ", Result: "ok"}}}

	f, err := ValidateKenfixReview(today, base, nil, nil)
	if err != nil || f.Checklist[0].Item != "Pintura" || f.Checklist[0].Result != "OK" || f.BlockPriority != nil {
		t.Fatalf("OK: %+v %v", f, err)
	}
	bad := map[string]func() (KenfixReviewFields, *string, *string){
		"fecha futura":     func() (KenfixReviewFields, *string, *string) { b := base; b.Date = "2026-12-17"; return b, nil, nil },
		"prioridad con OK": func() (KenfixReviewFields, *string, *string) { return base, ptr("ALTA"), nil },
		"fecha con OK":     func() (KenfixReviewFields, *string, *string) { return base, nil, ptr("2026-12-20") },
		"fecha con inmediato": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Status = KenfixBlockImmediate
			return b, nil, ptr("2026-12-20")
		},
		"prioridad inválida": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Status = KenfixBlockPending
			return b, ptr("URGENTE"), nil
		},
		"fecha imposible": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Status = KenfixBlockPending
			return b, nil, ptr("2026-02-31")
		},
		"fecha muy lejana": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Status = KenfixBlockPending
			return b, nil, ptr("2031-01-01")
		},
		"resultado inválido": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Checklist = []KenfixCheck{{Item: "x", Result: "MAL"}}
			return b, nil, nil
		},
		"punto repetido": func() (KenfixReviewFields, *string, *string) {
			b := base
			b.Checklist = []KenfixCheck{{Item: "x", Result: "OK"}, {Item: "X", Result: "OK"}}
			return b, nil, nil
		},
		"revisión muy antigua": func() (KenfixReviewFields, *string, *string) { b := base; b.Date = "2015-01-01"; return b, nil, nil },
	}
	for name, mk := range bad {
		f, p, d := mk()
		if _, err := ValidateKenfixReview(today, f, p, d); !IsKind(err, KindValidation) {
			t.Errorf("%s: esperado error de validación, obtenido %v", name, err)
		}
	}

	pend := base
	pend.Status = KenfixBlockPending
	f, err = ValidateKenfixReview(today, pend, nil, ptr("2026-12-20"))
	if err != nil || *f.BlockPriority != PriorityMedium || *f.BlockDate != "2026-12-20" {
		t.Fatalf("pendiente: %+v %v", f, err)
	}
	f, err = ValidateKenfixReview(today, pend, ptr("alta"), ptr(""))
	if err != nil || *f.BlockPriority != PriorityHigh || f.BlockDate != nil {
		t.Fatalf("sin fecha: %+v %v", f, err)
	}
}

func TestParseRoomNumber(t *testing.T) {
	for in, want := range map[string]int{"0205": 205, "205": 205, " 1107 ": 1107} {
		if n, ok := ParseRoomNumber(in); !ok || n != want {
			t.Errorf("%q: %d %v", in, n, ok)
		}
	}
	for _, in := range []string{"", "20a", "-3", "0", "1234567"} {
		if _, ok := ParseRoomNumber(in); ok {
			t.Errorf("%q debería ser inválido", in)
		}
	}
	if n, ok := AnyRoomNumber(float64(603)); !ok || n != 603 {
		t.Error("número JSON")
	}
	if n, ok := AnyRoomNumber("0603"); !ok || n != 603 {
		t.Error("texto con cero inicial")
	}
}

func TestKenfixSettingsApply(t *testing.T) {
	cur := DefaultKenfixSettings()
	bad := 0
	if _, err := (KenfixSettingsRequest{CycleMonths: &bad}).Apply(cur); err == nil {
		t.Error("ciclo 0")
	}
	cut := "25:00"
	if _, err := (KenfixSettingsRequest{ArrivalCutoff: &cut}).Apply(cur); err == nil {
		t.Error("hora inválida")
	}
	items := []string{" Pintura ", "pintura", "", "Ventana"}
	cut = "11:30"
	out, err := (KenfixSettingsRequest{ChecklistItems: &items, ArrivalCutoff: &cut}).Apply(cur)
	if err != nil || len(out.ChecklistItems) != 2 || out.ArrivalCutoff != "11:30" || out.CycleMonths != 6 {
		t.Fatalf("%+v %v", out, err)
	}
	empty := []string{" "}
	if _, err := (KenfixSettingsRequest{ChecklistItems: &empty}).Apply(cur); err == nil {
		t.Error("checklist vacío")
	}
	if !HasArrivalWord("Departed/ Arrival") || !HasArrivalWord("departed/arrival") || HasArrivalWord("Not Reserved") {
		t.Error("llegada")
	}
}
