package handlers_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func templateOf(t *testing.T, app *testApp, user string, typ domain.ControlType) domain.ControlTemplate {
	t.Helper()
	var list []domain.ControlTemplate
	expect(t, app.do("GET", "/v1/control-templates?type="+string(typ), user, nil), http.StatusOK, &list)
	if len(list) != 1 {
		t.Fatalf("se esperaba 1 plantilla %s, hay %d", typ, len(list))
	}
	return list[0]
}

func checklistValues(tpl domain.ControlTemplate, off string) []domain.ControlValueInput {
	var values []domain.ControlValueInput
	for _, it := range tpl.Items {
		st := "ON"
		if it.Key == off {
			st = "OFF"
		}
		values = append(values, domain.ControlValueInput{Key: it.Key, State: &st})
	}
	return values
}

func TestControlTemplatesAndPermissions(t *testing.T) {
	app := newTestApp(t)
	a := templateOf(t, app, mock.UserTechA, domain.ControlDailyChecklist)
	if len(a.Items) != 6 || a.Version != 1 || len(a.ExpectedShifts) != 2 {
		t.Fatalf("check list inesperado: %+v", a)
	}
	b := templateOf(t, app, mock.UserTechB, domain.ControlDailyChecklist)
	if a.ID == b.ID {
		t.Fatal("los hoteles comparten plantilla")
	}
	var all []domain.ControlTemplate
	expect(t, app.do("GET", "/v1/control-templates", mock.UserAdminA, nil), http.StatusOK, &all)
	if len(all) != 2 {
		t.Fatalf("plantillas del hotel: %d", len(all))
	}
	expect(t, app.do("GET", "/v1/control-templates?type=OTRO", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	// un solicitante no usa los módulos de planta
	expect(t, app.do("GET", "/v1/control-templates", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/control-runs", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/standards", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/equipment", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/control-templates", "", nil), http.StatusUnauthorized, nil)
	// SUPERADMIN tiene que elegir hotel
	expect(t, app.do("GET", "/v1/control-templates", mock.UserSuperAdmin, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/control-templates", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", mock.HotelB)), http.StatusOK, nil)
}

func TestControlRunIdempotentAndIsolated(t *testing.T) {
	app := newTestApp(t)
	tpl := templateOf(t, app, mock.UserTechA, domain.ControlDailyChecklist)
	id := uuid.NewString()
	req := domain.CreateControlRunRequest{ID: id, Type: "DAILY_CHECKLIST", Shift: "NIGHT", Values: checklistValues(tpl, "state:GEN")}

	var run domain.ControlRun
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, req), http.StatusCreated, &run)
	if run.ID != id || run.DownCount != 1 || run.Shift != domain.ShiftNight || len(run.Values) != 6 || run.OperatorName != "Carlos Gómez" {
		t.Fatalf("control guardado: %+v", run)
	}

	// reintento con el mismo id: 200 y el mismo control, aunque cambien los valores
	req.Values = checklistValues(tpl, "")
	var again domain.ControlRun
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, req), http.StatusOK, &again)
	if again.ID != id || again.DownCount != 1 {
		t.Fatalf("el reintento no devolvió el original: %+v", again)
	}
	var page domain.Page[domain.ControlRun]
	expect(t, app.do("GET", "/v1/control-runs?type=DAILY_CHECKLIST", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].Values != nil {
		t.Fatalf("listado: %+v", page)
	}

	// el mismo id desde otro hotel: 409, sin revelar el control
	tplB := templateOf(t, app, mock.UserTechB, domain.ControlDailyChecklist)
	rr := app.do("POST", "/v1/control-runs", mock.UserTechB, domain.CreateControlRunRequest{ID: id, Type: "DAILY_CHECKLIST", Values: checklistValues(tplB, "")})
	expect(t, rr, http.StatusConflict, nil)
	if errorCode(t, rr) != "ID_TAKEN" {
		t.Fatalf("código: %s", errorCode(t, rr))
	}
	expect(t, app.do("GET", "/v1/control-runs/"+id, mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/control-runs", mock.UserTechB, nil), http.StatusOK, &page)
	if len(page.Items) != 0 {
		t.Fatal("el hotel B ve controles del A")
	}
	var latest struct{ Run *domain.ControlRun }
	expect(t, app.do("GET", "/v1/control-runs/latest?type=DAILY_CHECKLIST", mock.UserTechB, nil), http.StatusOK, &latest)
	if latest.Run != nil {
		t.Fatal("el hotel B no tiene controles")
	}
	expect(t, app.do("GET", "/v1/control-runs/latest?type=DAILY_CHECKLIST", mock.UserTechA, nil), http.StatusOK, &latest)
	if latest.Run == nil || latest.Run.ID != id || len(latest.Run.Values) != 6 {
		t.Fatalf("último control: %+v", latest.Run)
	}
	expect(t, app.do("GET", "/v1/control-runs/latest", mock.UserTechA, nil), http.StatusBadRequest, nil)

	// un ítem del hotel A en un control del hotel B no existe
	bad := domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "DAILY_CHECKLIST",
		Values: []domain.ControlValueInput{{ItemID: tpl.Items[0].ID, State: ptr("ON")}}}
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechB, bad), http.StatusBadRequest, nil)
	// tampoco puede subir fotos a un control ajeno
	expect(t, uploadTo(app, "/v1/control-runs/"+id+"/attachments", mock.UserTechB), http.StatusNotFound, nil)
	var att domain.Attachment
	expect(t, uploadTo(app, "/v1/control-runs/"+id+"/attachments", mock.UserTechA), http.StatusCreated, &att)
	var detail domain.ControlRun
	expect(t, app.do("GET", "/v1/control-runs/"+id, mock.UserAdminA, nil), http.StatusOK, &detail)
	if len(detail.Photos) != 1 || detail.Photos[0].ID != att.ID {
		t.Fatalf("fotos del control: %+v", detail.Photos)
	}
}

func uploadTo(app *testApp, path, userID string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "foto.png")
	_, _ = fw.Write(pngBytes)
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+app.token(userID))
	rr := httptest.NewRecorder()
	app.router.ServeHTTP(rr, req)
	return rr
}

func TestControlRunValidation(t *testing.T) {
	app := newTestApp(t)
	post := func(user string, req domain.CreateControlRunRequest) *httptest.ResponseRecorder {
		return app.do("POST", "/v1/control-runs", user, req)
	}
	on := ptr("ON")
	cases := map[string]domain.CreateControlRunRequest{
		"id inválido":       {ID: "123", Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
		"sin valores":       {ID: uuid.NewString(), Type: "DAILY_CHECKLIST"},
		"tipo inválido":     {ID: uuid.NewString(), Type: "X", Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
		"ítem inexistente":  {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:NOPE", State: on}}},
		"ítem repetido":     {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", State: on}, {Key: "state:TG", State: on}}},
		"estado inválido":   {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", State: ptr("IN_SERVICE")}}},
		"número en estado":  {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", Number: ptr(1.0)}}},
		"falta el número":   {ID: uuid.NewString(), Type: "HOT_WATER_ROUTINE", Values: []domain.ControlValueInput{{Key: "temp:C1"}}},
		"turno inválido":    {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Shift: "SIESTA", Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
		"fecha futura":      {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", PerformedAt: ptr(time.Now().Add(time.Hour)), Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
		"fecha muy vieja":   {ID: uuid.NewString(), Type: "DAILY_CHECKLIST", PerformedAt: ptr(time.Now().Add(-8 * 24 * time.Hour)), Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
		"plantilla de otro": {ID: uuid.NewString(), TemplateID: ptr(templateOf(t, app, mock.UserTechB, domain.ControlDailyChecklist).ID), Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) { expect(t, post(mock.UserTechA, req), http.StatusBadRequest, nil) })
	}
	ok := domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: []domain.ControlValueInput{{Key: "state:TG", State: on}}}
	expect(t, post(mock.UserAppA, ok), http.StatusForbidden, nil)
	expect(t, post(mock.UserAdminA, ok), http.StatusCreated, nil)
}

func TestControlRunShiftAndOutOfRange(t *testing.T) {
	app := newTestApp(t)
	// 12:30 UTC = 09:30 en Montevideo: turno mañana, mismo día local
	app.setClock(time.Date(2026, 6, 1, 12, 30, 0, 0, time.UTC))

	req := domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "HOT_WATER_ROUTINE", Values: []domain.ControlValueInput{
		{Key: "status:C1", State: ptr("in_service")},
		{Key: "temp:C1", Number: ptr(70.0)},
		{Key: "temp:ACS", Number: ptr(55.0)},
		{Key: "temp:C3", Number: ptr(99.0)}, // sin estándar: nunca fuera de rango
		{Key: "status:C3", State: ptr("OUT_OF_SERVICE")},
	}}
	var run domain.ControlRun
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, req), http.StatusCreated, &run)
	if run.Shift != domain.ShiftMorning || run.LocalDate != "2026-06-01" || run.OutOfRangeCount != 1 || run.DownCount != 1 {
		t.Fatalf("control: shift=%s fecha=%s fuera=%d caídos=%d", run.Shift, run.LocalDate, run.OutOfRangeCount, run.DownCount)
	}
	for _, v := range run.Values {
		if v.Key == "temp:C1" && (!v.OutOfRange || *v.NormalMin != 55 || *v.NormalMax != 65 || *v.Unit != "°C") {
			t.Fatalf("temp:C1: %+v", v)
		}
	}

	// 01:00 local del 2 de junio: turno noche, fecha local 2026-06-02
	night := domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "DAILY_CHECKLIST",
		PerformedAt: ptr(time.Date(2026, 6, 2, 4, 0, 0, 0, time.UTC)), Values: []domain.ControlValueInput{{Key: "state:TG", State: ptr("ON")}}}
	app.setClock(time.Date(2026, 6, 2, 12, 30, 0, 0, time.UTC))
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, night), http.StatusCreated, &run)
	if run.Shift != domain.ShiftNight || run.LocalDate != "2026-06-02" {
		t.Fatalf("turno noche: %s %s", run.Shift, run.LocalDate)
	}

	var page domain.Page[domain.ControlRun]
	expect(t, app.do("GET", "/v1/control-runs?from=2026-06-02&to=2026-06-02", mock.UserTechA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].ID != night.ID {
		t.Fatalf("filtro por fecha: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/control-runs?from=ayer", mock.UserTechA, nil), http.StatusBadRequest, nil)

	t.Run("paginado", func(t *testing.T) {
		var p1, p2 domain.Page[domain.ControlRun]
		expect(t, app.do("GET", "/v1/control-runs?limit=1", mock.UserTechA, nil), http.StatusOK, &p1)
		if len(p1.Items) != 1 || p1.NextCursor == "" || p1.Items[0].ID != night.ID {
			t.Fatalf("página 1: %+v", p1)
		}
		expect(t, app.do("GET", "/v1/control-runs?limit=1&before="+p1.NextCursor, mock.UserTechA, nil), http.StatusOK, &p2)
		if len(p2.Items) != 1 || p2.NextCursor != "" || p2.Items[0].ID != req.ID {
			t.Fatalf("página 2: %+v", p2)
		}
	})
}

func TestStandardsAndItemEdit(t *testing.T) {
	app := newTestApp(t)
	var standards []domain.Standard
	expect(t, app.do("GET", "/v1/standards", mock.UserTechA, nil), http.StatusOK, &standards)
	var c1 *domain.Standard
	for i := range standards {
		if standards[i].Key == "temp:C1" {
			c1 = &standards[i]
		}
	}
	if c1 == nil || *c1.NormalMin != 55 || *c1.NormalMax != 65 || c1.TemplateType != domain.ControlHotWaterRoutine {
		t.Fatalf("estándar C1: %+v", c1)
	}

	// control cargado con el estándar viejo
	var run domain.ControlRun
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "HOT_WATER_ROUTINE",
		Values: []domain.ControlValueInput{{Key: "temp:C1", Number: ptr(70.0)}}}), http.StatusCreated, &run)

	path := "/v1/control-template-items/" + c1.ItemID
	expect(t, app.do("PATCH", path, mock.UserTechA, map[string]any{"normalMax": 75}), http.StatusForbidden, nil)
	expect(t, app.do("PATCH", path, mock.UserAdminB, map[string]any{"normalMax": 75}), http.StatusNotFound, nil)
	expect(t, app.do("PATCH", path, mock.UserAdminA, map[string]any{"normalMin": 80}), http.StatusBadRequest, nil)
	var item domain.ControlTemplateItem
	expect(t, app.do("PATCH", path, mock.UserAdminA, map[string]any{"normalMax": 75, "label": "Caldera 1"}), http.StatusOK, &item)
	if *item.NormalMax != 75 || *item.NormalMin != 55 || item.Label != "Caldera 1" {
		t.Fatalf("ítem editado: %+v", item)
	}
	// null borra el mínimo
	expect(t, app.do("PATCH", path, mock.UserAdminA, map[string]any{"normalMin": nil}), http.StatusOK, &item)
	if item.NormalMin != nil || *item.NormalMax != 75 {
		t.Fatalf("mínimo borrado: %+v", item)
	}
	sac := templateOf(t, app, mock.UserAdminA, domain.ControlHotWaterRoutine)
	if sac.Version != 3 {
		t.Fatalf("la versión de la plantilla debería subir con cada cambio: %d", sac.Version)
	}
	// el control viejo conserva el estándar con el que se cargó
	var old domain.ControlRun
	expect(t, app.do("GET", "/v1/control-runs/"+run.ID, mock.UserTechA, nil), http.StatusOK, &old)
	if v := old.Values[0]; !v.OutOfRange || *v.NormalMax != 65 || old.TemplateVersion != 1 {
		t.Fatalf("control viejo: %+v (versión %d)", v, old.TemplateVersion)
	}
	// un ítem de estado no tiene rango
	var stateItem string
	for _, it := range sac.Items {
		if it.Key == "status:C1" {
			stateItem = it.ID
		}
	}
	expect(t, app.do("PATCH", "/v1/control-template-items/"+stateItem, mock.UserAdminA, map[string]any{"normalMin": 1}), http.StatusBadRequest, nil)

	// desactivar un ítem lo saca de la plantilla (y ya no se puede cargar)
	expect(t, app.do("PATCH", "/v1/control-template-items/"+stateItem, mock.UserAdminA, map[string]any{"active": false}), http.StatusOK, nil)
	if n := len(templateOf(t, app, mock.UserTechA, domain.ControlHotWaterRoutine).Items); n != len(sac.Items)-1 {
		t.Fatalf("ítems activos: %d", n)
	}
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{ID: uuid.NewString(), Type: "HOT_WATER_ROUTINE",
		Values: []domain.ControlValueInput{{Key: "status:C1", State: ptr("IN_SERVICE")}}}), http.StatusBadRequest, nil)
}

func TestEquipment(t *testing.T) {
	app := newTestApp(t)
	var list []domain.Equipment
	expect(t, app.do("GET", "/v1/equipment", mock.UserTechA, nil), http.StatusOK, &list)
	if len(list) == 0 {
		t.Fatal("el hotel tiene equipos por defecto")
	}
	var sectors []domain.CatalogItem
	expect(t, app.do("GET", "/v1/sectors", mock.UserAdminA, nil), http.StatusOK, &sectors)
	var sectorsB []domain.CatalogItem
	expect(t, app.do("GET", "/v1/sectors", mock.UserAdminB, nil), http.StatusOK, &sectorsB)

	body := map[string]any{"system": "pumps", "name": "Bomba de riego", "code": "b-rieg", "sectorId": sectors[0].ID}
	expect(t, app.do("POST", "/v1/equipment", mock.UserTechA, body), http.StatusForbidden, nil)
	var e domain.Equipment
	expect(t, app.do("POST", "/v1/equipment", mock.UserAdminA, body), http.StatusCreated, &e)
	if e.System != domain.SystemPumps || e.Code == nil || *e.Code != "B-RIEG" || e.Sector == nil || *e.Sector != sectors[0].Name {
		t.Fatalf("equipo creado: %+v", e)
	}
	expect(t, app.do("POST", "/v1/equipment", mock.UserAdminA, body), http.StatusConflict, nil)
	expect(t, app.do("POST", "/v1/equipment", mock.UserAdminA, map[string]any{"system": "X", "name": "Y"}), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/equipment", mock.UserAdminA, map[string]any{"system": "HVAC"}), http.StatusBadRequest, nil)
	// sector de otro hotel
	expect(t, app.do("POST", "/v1/equipment", mock.UserAdminA, map[string]any{"system": "HVAC", "name": "Split", "sectorId": sectorsB[0].ID}), http.StatusBadRequest, nil)

	expect(t, app.do("PATCH", "/v1/equipment/"+e.ID, mock.UserAdminB, map[string]any{"active": false}), http.StatusNotFound, nil)
	expect(t, app.do("PATCH", "/v1/equipment/"+e.ID, mock.UserAdminA, map[string]any{"active": false, "code": nil, "sectorId": nil}), http.StatusOK, &e)
	if e.Active || e.Code != nil || e.SectorID != nil {
		t.Fatalf("equipo editado: %+v", e)
	}
	var active, all []domain.Equipment
	expect(t, app.do("GET", "/v1/equipment", mock.UserAdminA, nil), http.StatusOK, &active)
	expect(t, app.do("GET", "/v1/equipment?includeInactive=true", mock.UserAdminA, nil), http.StatusOK, &all)
	if len(all) != len(active)+1 {
		t.Fatalf("inactivos: %d vs %d", len(all), len(active))
	}
	var listB []domain.Equipment
	expect(t, app.do("GET", "/v1/equipment?includeInactive=true", mock.UserAdminB, nil), http.StatusOK, &listB)
	for _, x := range listB {
		if x.ID == e.ID {
			t.Fatal("el hotel B ve un equipo del A")
		}
	}
}
