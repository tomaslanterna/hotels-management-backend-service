package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

// poolRun arma una rutina de piscina como la de la planilla: equipos en Bien,
// caldera fuera de servicio, skimmer y fondo abiertos, aspiración cerrada.
// Sal y ajustes no van (son opcionales).
func poolRun(ph float64, overrides map[string]string) domain.CreateControlRunRequest {
	states := map[string]string{
		"state:FILTRO": "OK", "state:BOMBA": "OK", "state:TE": "OK", "state:CLOR": "OK",
		"state:C3": "OUT_OF_SERVICE", "state:V-SKIM": "OPEN", "state:V-ASP": "CLOSED", "state:V-FONDO": "OPEN",
	}
	for k, v := range overrides {
		states[k] = v
	}
	values := []domain.ControlValueInput{
		{Key: "num:ph", Number: ptr(ph)},
		{Key: "num:cl", Number: ptr(3.0)},
		{Key: "num:temp", Number: ptr(28.4)},
	}
	for k, v := range states {
		values = append(values, domain.ControlValueInput{Key: k, State: ptr(v)})
	}
	return domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "POOL_ROUTINE", Values: values}
}

func TestPoolRoutineTemplate(t *testing.T) {
	app := newTestApp(t)
	a := templateOf(t, app, mock.UserTechA, domain.ControlPoolRoutine)
	b := templateOf(t, app, mock.UserTechB, domain.ControlPoolRoutine)
	if a.ID == b.ID {
		t.Fatal("los hoteles comparten la plantilla de piscina")
	}
	if a.Name != "Rutina piscina" || len(a.Items) != 14 || len(a.ExpectedShifts) != 2 ||
		a.ExpectedShifts[0] != domain.ShiftMorning || a.ExpectedShifts[1] != domain.ShiftNight {
		t.Fatalf("plantilla de piscina: %+v", a)
	}
	byKey := map[string]domain.ControlTemplateItem{}
	for _, it := range a.Items {
		byKey[it.Key] = it
	}
	if ph := byKey["num:ph"]; ph.Kind != domain.ItemKindNumber || *ph.NormalMin != 7.2 || *ph.NormalMax != 7.6 || ph.Unit != nil {
		t.Fatalf("pH: %+v", ph)
	}
	for key, opts := range map[string]domain.StateOptions{
		"state:FILTRO": domain.StatesOkFail, "state:C3": domain.StatesInService, "state:V-FONDO": domain.StatesOpenClose,
	} {
		if it := byKey[key]; it.StateOptions == nil || *it.StateOptions != opts {
			t.Fatalf("%s: %+v", key, it)
		}
	}
	if byKey["state:FILTRO"].EquipmentID == nil || byKey["state:V-SKIM"].EquipmentID != nil {
		t.Fatal("el filtro tiene que estar vinculado a su equipo y las válvulas no")
	}
}

func TestPoolRoutineCreate(t *testing.T) {
	app := newTestApp(t)
	// 21:00 en Montevideo: el control de la tarde/noche lo manda el front como NIGHT
	app.setClock(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	req := poolRun(7.8, nil)
	req.Shift = "NIGHT"
	req.Notes = ptr("Se limpia el filtro.")

	var run domain.ControlRun
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, req), http.StatusCreated, &run)
	// sin sal ni ajustes: 3 números + 8 estados
	if run.Type != domain.ControlPoolRoutine || run.Shift != domain.ShiftNight || len(run.Values) != 11 ||
		run.OutOfRangeCount != 1 || run.DownCount != 1 || *run.Notes != "Se limpia el filtro." {
		t.Fatalf("rutina: tipo=%s turno=%s valores=%d fuera=%d caídos=%d", run.Type, run.Shift, len(run.Values), run.OutOfRangeCount, run.DownCount)
	}

	// con los opcionales cargados, una hora después
	app.setClock(time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC))
	withOptional := poolRun(7.2, nil)
	withOptional.Values = append(withOptional.Values,
		domain.ControlValueInput{Key: "num:salt", Number: ptr(3200.0)},
		domain.ControlValueInput{Key: "num:salt_add", Number: ptr(25.0)},
		domain.ControlValueInput{Key: "num:ph_add", Number: ptr(1.5)})
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, withOptional), http.StatusCreated, &run)
	if len(run.Values) != 14 || run.OutOfRangeCount != 0 {
		t.Fatalf("rutina con opcionales: valores=%d fuera=%d", len(run.Values), run.OutOfRangeCount)
	}

	var latest struct{ Run *domain.ControlRun }
	expect(t, app.do("GET", "/v1/control-runs/latest?type=POOL_ROUTINE", mock.UserTechA, nil), http.StatusOK, &latest)
	if latest.Run == nil || latest.Run.ID != withOptional.ID {
		t.Fatalf("último control: %+v", latest.Run)
	}
	var page domain.Page[domain.ControlRun]
	expect(t, app.do("GET", "/v1/control-runs?type=POOL_ROUTINE", mock.UserTechA, nil), http.StatusOK, &page)
	if len(page.Items) != 2 || page.Items[0].Values != nil {
		t.Fatalf("historial sin valores: %+v", page.Items)
	}
	// el historial de la piscina muestra pH y temperatura por fila
	expect(t, app.do("GET", "/v1/control-runs?type=POOL_ROUTINE&withValues=true", mock.UserTechA, nil), http.StatusOK, &page)
	if len(page.Items) != 2 || len(page.Items[0].Values) != 14 || len(page.Items[1].Values) != 11 {
		t.Fatalf("historial con valores: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/control-runs?withValues=quizas", mock.UserTechA, nil), http.StatusBadRequest, nil)
}

func TestPoolRoutineInvalidState(t *testing.T) {
	app := newTestApp(t)
	cases := map[string]map[string]string{
		"válvula en falla":   {"state:V-SKIM": "FAIL"},
		"equipo abierto":     {"state:FILTRO": "OPEN"},
		"equipo encendido":   {"state:BOMBA": "ON"},
		"caldera en falla":   {"state:C3": "FAIL"},
		"equipo en servicio": {"state:TE": "IN_SERVICE"},
	}
	for name, o := range cases {
		t.Run(name, func(t *testing.T) {
			expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, poolRun(7.2, o)), http.StatusBadRequest, nil)
		})
	}
	// un estado de la piscina no vale en el check list
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{
		ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", State: ptr("OK")}}}), http.StatusBadRequest, nil)
	// el pH es un número
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{
		ID: uuid.NewString(), Type: "POOL_ROUTINE", Values: []domain.ControlValueInput{{Key: "num:ph", State: ptr("OK")}}}), http.StatusBadRequest, nil)
	// en minúsculas se normaliza
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, poolRun(7.2, map[string]string{"state:V-ASP": "open"})), http.StatusCreated, nil)
}

func TestPoolRoutineHomeAlerts(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC)) // 12:00 en Montevideo

	// bomba en falla y pH bajo; la caldera fuera de servicio y las válvulas no alertan
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, poolRun(7.0, map[string]string{"state:BOMBA": "FAIL"})), http.StatusCreated, nil)

	var h domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechA, nil), http.StatusOK, &h)
	if len(h.Alerts.Down) != 1 || h.Alerts.Down[0].Key != "state:BOMBA" || h.Alerts.Down[0].Type != domain.ControlPoolRoutine {
		t.Fatalf("equipos caídos: %+v", h.Alerts.Down)
	}
	if len(h.Alerts.OutOfRange) != 1 || h.Alerts.OutOfRange[0].Key != "num:ph" || *h.Alerts.OutOfRange[0].Number != 7.0 {
		t.Fatalf("fuera de rango: %+v", h.Alerts.OutOfRange)
	}
	done := map[domain.Shift]bool{}
	for _, it := range h.Routines.Items {
		if it.Type == domain.ControlPoolRoutine {
			done[it.Shift] = it.Done
		}
	}
	if len(done) != 2 || !done[domain.ShiftMorning] || done[domain.ShiftNight] {
		t.Fatalf("rutinas de piscina: %+v", done)
	}

	// un control nuevo con todo bien limpia las alertas
	app.setClock(time.Date(2026, 6, 10, 16, 0, 0, 0, time.UTC))
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, poolRun(7.4, nil)), http.StatusCreated, nil)
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechA, nil), http.StatusOK, &h)
	if len(h.Alerts.Down) != 0 || len(h.Alerts.OutOfRange) != 0 {
		t.Fatalf("alertas después de corregir: %+v %+v", h.Alerts.Down, h.Alerts.OutOfRange)
	}
}

func TestPoolRoutineIsolation(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC))
	req := poolRun(6.8, map[string]string{"state:FILTRO": "FAIL"})
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, req), http.StatusCreated, nil)

	// el hotel B no ve el control, ni sus alertas, ni puede reusar su id
	expect(t, app.do("GET", "/v1/control-runs/"+req.ID, mock.UserTechB, nil), http.StatusNotFound, nil)
	var latest struct{ Run *domain.ControlRun }
	expect(t, app.do("GET", "/v1/control-runs/latest?type=POOL_ROUTINE", mock.UserTechB, nil), http.StatusOK, &latest)
	if latest.Run != nil {
		t.Fatalf("el hotel B ve el control del A: %+v", latest.Run)
	}
	var hb domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechB, nil), http.StatusOK, &hb)
	if len(hb.Alerts.Down) != 0 || len(hb.Alerts.OutOfRange) != 0 || hb.Routines.Done != 0 {
		t.Fatalf("inicio del hotel B: %+v", hb)
	}
	reuse := poolRun(7.2, nil)
	reuse.ID = req.ID
	rr := app.do("POST", "/v1/control-runs", mock.UserTechB, reuse)
	expect(t, rr, http.StatusConflict, nil)

	// la plantilla del A no sirve en el B
	tplA := templateOf(t, app, mock.UserTechA, domain.ControlPoolRoutine)
	other := poolRun(7.2, nil)
	other.Type, other.TemplateID = "", &tplA.ID
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechB, other), http.StatusBadRequest, nil)
}
