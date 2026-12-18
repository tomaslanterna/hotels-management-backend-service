package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func reading(date string, rooms int, gas, water float64) domain.CreateConsumptionReadingRequest {
	return domain.CreateConsumptionReadingRequest{ID: uuid.NewString(), Date: date, OccupiedRooms: &rooms, GasReading: &gas, WaterReading: &water}
}

func TestConsumptionReadings(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC)) // 12:00 en Montevideo

	var meters []domain.Meter
	expect(t, app.do("GET", "/v1/meters", mock.UserTechA, nil), http.StatusOK, &meters)
	if len(meters) != 2 || meters[0].Kind != domain.MeterGas || meters[1].Unit != "m³" {
		t.Fatalf("medidores: %+v", meters)
	}
	var latest struct{ Reading *domain.ConsumptionReading }
	expect(t, app.do("GET", "/v1/consumption-readings/latest", mock.UserTechA, nil), http.StatusOK, &latest)
	if latest.Reading != nil {
		t.Fatal("todavía no hay lecturas")
	}

	d1 := reading("2026-06-08", 40, 1000, 500)
	var r1 domain.ConsumptionReading
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, d1), http.StatusCreated, &r1)
	if r1.Date != "2026-06-08" || r1.OccupiedRooms != 40 || len(r1.Readings) != 2 || r1.RecordedByName != "Carlos Gómez" {
		t.Fatalf("lectura: %+v", r1)
	}
	// reintento con el mismo id: 200, sin duplicar
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, d1), http.StatusOK, nil)
	// otra lectura para el mismo día: 409
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserAdminA, reading("2026-06-08", 1, 1001, 501)), http.StatusConflict, nil)
	// el mismo id en otro hotel: 409 ID_TAKEN
	rr := app.do("POST", "/v1/consumption-readings", mock.UserTechB, reading("2026-06-08", 1, 1, 1))
	expect(t, rr, http.StatusCreated, nil)
	other := reading("2026-06-07", 1, 1, 1)
	other.ID = d1.ID
	rr = app.do("POST", "/v1/consumption-readings", mock.UserTechB, other)
	expect(t, rr, http.StatusConflict, nil)
	if errorCode(t, rr) != "ID_TAKEN" {
		t.Fatalf("código: %s", errorCode(t, rr))
	}

	// lectura menor que la anterior: 400 READING_DECREASED (salvo cambio de medidor)
	rr = app.do("POST", "/v1/consumption-readings", mock.UserTechA, reading("2026-06-09", 50, 990, 520))
	expect(t, rr, http.StatusBadRequest, nil)
	if errorCode(t, rr) != "READING_DECREASED" {
		t.Fatalf("código: %s", errorCode(t, rr))
	}
	d2 := reading("2026-06-10", 0, 1100, 560) // hoy, sin ocupación
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, d2), http.StatusCreated, nil)
	// cargar un día intermedio mayor que la lectura siguiente tampoco vale
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, reading("2026-06-09", 50, 1200, 520)), http.StatusBadRequest, nil)
	d15 := reading("2026-06-09", 50, 1050, 520)
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, d15), http.StatusCreated, nil)

	var page domain.Page[domain.ConsumptionReading]
	expect(t, app.do("GET", "/v1/consumption-readings?from=2026-06-01&to=2026-06-10", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 3 || page.Items[0].Date != "2026-06-10" || page.Items[2].Date != "2026-06-08" {
		t.Fatalf("listado: %+v", page.Items)
	}
	day8, day9, day10 := page.Items[2], page.Items[1], page.Items[0]
	if g := day8.Readings[0]; *g.Consumption != 50 || *g.PeriodDays != 1 || *g.PerRoom != 1.25 {
		t.Fatalf("gas del 8: %+v", g)
	}
	// el gas se reparte por las 2 cocinas del hotel A; el agua no
	if g := day8.Readings[0]; g.PerKitchenDay == nil || *g.PerKitchenDay != 25 || day8.Readings[1].PerKitchenDay != nil {
		t.Fatalf("gas por cocina del 8: %+v", day8.Readings)
	}
	if w := day9.Readings[1]; *w.Consumption != 40 || *w.PerRoom != 0.8 {
		t.Fatalf("agua del 9: %+v", w)
	}
	if day10.Readings[0].Consumption != nil {
		t.Fatal("la última lectura no tiene consumo todavía")
	}
	// el rango que termina antes de la última lectura igual calcula el consumo del último día
	expect(t, app.do("GET", "/v1/consumption-readings?from=2026-06-08&to=2026-06-08", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 || *page.Items[0].Readings[0].Consumption != 50 {
		t.Fatalf("rango de un día: %+v", page.Items)
	}

	// cambio de medidor: puede bajar y no se calcula consumo entre las dos
	app.setClock(time.Date(2026, 6, 11, 15, 0, 0, 0, time.UTC))
	var gasID, waterID = meters[0].ID, meters[1].ID
	rooms := 30
	replaced := domain.CreateConsumptionReadingRequest{ID: uuid.NewString(), OccupiedRooms: &rooms, Readings: []domain.MeterReadingInput{
		{MeterID: gasID, Value: ptr(3.0), MeterReplaced: true}, {MeterID: waterID, Value: ptr(600.0)},
	}}
	var r4 domain.ConsumptionReading
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, replaced), http.StatusCreated, &r4)
	if r4.Date != "2026-06-11" || !r4.Readings[0].MeterReplaced {
		t.Fatalf("lectura con cambio de medidor: %+v", r4)
	}
	var d10 domain.ConsumptionReading
	expect(t, app.do("GET", "/v1/consumption-readings/"+d2.ID, mock.UserTechA, nil), http.StatusOK, &d10)
	if d10.Readings[0].Consumption != nil || *d10.Readings[1].Consumption != 40 || d10.Readings[1].PerRoom != nil {
		t.Fatalf("día 10 (ocupación 0, gas reemplazado): %+v", d10.Readings)
	}
	expect(t, app.do("GET", "/v1/consumption-readings/latest", mock.UserTechA, nil), http.StatusOK, &latest)
	if latest.Reading == nil || latest.Reading.ID != r4.ID || *latest.Reading.GasReading != 3 {
		t.Fatalf("última: %+v", latest.Reading)
	}

	// aislamiento: el hotel B no ve ni puede leer las del A
	expect(t, app.do("GET", "/v1/consumption-readings/"+d2.ID, mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/consumption-readings?from=2026-06-01&to=2026-06-30", mock.UserTechB, nil), http.StatusOK, &page)
	if len(page.Items) != 1 {
		t.Fatalf("el hotel B tiene 1 lectura: %d", len(page.Items))
	}
}

func TestConsumptionValidation(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC))
	post := func(user string, req domain.CreateConsumptionReadingRequest) int {
		return app.do("POST", "/v1/consumption-readings", user, req).Code
	}
	tooMany := reading("2026-06-10", 93, 1, 1) // el hotel A tiene 92 habitaciones
	noRooms := reading("2026-06-10", 1, 1, 1)
	noRooms.OccupiedRooms = nil
	noWater := reading("2026-06-10", 1, 1, 1)
	noWater.WaterReading = nil
	badID := reading("2026-06-10", 1, 1, 1)
	badID.ID = "abc"
	for name, req := range map[string]domain.CreateConsumptionReadingRequest{
		"más ocupadas que habitaciones": tooMany,
		"ocupación negativa":            reading("2026-06-10", -1, 1, 1),
		"sin ocupación":                 noRooms,
		"falta un medidor":              noWater,
		"fecha futura":                  reading("2026-06-11", 1, 1, 1),
		"fecha inválida":                reading("10/06/2026", 1, 1, 1),
		"id inválido":                   badID,
		"lectura negativa":              reading("2026-06-10", 1, -5, 1),
	} {
		if code := post(mock.UserTechA, req); code != http.StatusBadRequest {
			t.Errorf("%s: esperado 400, obtenido %d", name, code)
		}
	}
	if code := post(mock.UserAppA, reading("2026-06-10", 1, 1, 1)); code != http.StatusForbidden {
		t.Errorf("solicitante: %d", code)
	}
	expect(t, app.do("GET", "/v1/consumption-readings", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/consumption-readings?from=2025-01-01&to=2026-06-10", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/consumption-readings?from=2026-06-10&to=2026-06-01", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	// 92 = total: válido; sin id lo genera el servidor
	full := reading("2026-06-10", 92, 1, 1)
	full.ID = ""
	var got domain.ConsumptionReading
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserAdminA, full), http.StatusCreated, &got)
	if _, err := uuid.Parse(got.ID); err != nil {
		t.Fatalf("id generado: %q", got.ID)
	}
	// un medidor desactivado ya no es obligatorio
	app.store.SetMeterActive(mock.HotelA, domain.MeterWater, false)
	onlyGas := reading("2026-06-09", 1, 1, 1)
	onlyGas.WaterReading = nil
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, onlyGas), http.StatusCreated, nil)
}
