package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestHomeToday(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC)) // 12:00 en Montevideo

	var h domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechA, nil), http.StatusOK, &h)
	if h.Date != "2026-06-10" || h.Hotel.ID != mock.HotelA || h.Routines == nil || h.Routines.Expected != 5 || h.Routines.Done != 0 {
		t.Fatalf("inicio vacío: %+v", h)
	}
	if h.Consumption.Done || len(h.Alerts.OutOfRange) != 0 || h.Logbook.Pending != 0 || len(h.Logbook.Latest) != 0 {
		t.Fatalf("inicio vacío: %+v", h)
	}
	if h.Orders.Pending != 1 || h.Orders.InProgress != 1 || h.Orders.AssignedToMe != 1 {
		t.Fatalf("órdenes del técnico: %+v", h.Orders)
	}

	// el solicitante solo cuenta sus órdenes (no la que cargó el técnico)
	expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Cocina", Description: "Pierde la canilla"}), http.StatusCreated, nil)
	var ha domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserAppA, nil), http.StatusOK, &ha)
	if ha.Routines != nil || ha.Alerts != nil || ha.Logbook != nil || ha.Consumption != nil || ha.Orders.Pending != 1 || ha.Orders.InProgress != 1 {
		t.Fatalf("inicio del solicitante: %+v", ha)
	}

	// check list de la mañana con el generador apagado y SAC con la caldera fuera de rango
	tpl := templateOf(t, app, mock.UserTechA, domain.ControlDailyChecklist)
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{
		ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Values: checklistValues(tpl, "state:GEN")}), http.StatusCreated, nil)
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{
		ID: uuid.NewString(), Type: "HOT_WATER_ROUTINE", Values: []domain.ControlValueInput{{Key: "temp:C1", Number: ptr(70.0)}}}), http.StatusCreated, nil)
	// el turno noche de ayer no cuenta para hoy
	expect(t, app.do("POST", "/v1/control-runs", mock.UserTechA, domain.CreateControlRunRequest{
		ID: uuid.NewString(), Type: "DAILY_CHECKLIST", Shift: "NIGHT", PerformedAt: ptr(time.Date(2026, 6, 9, 23, 0, 0, 0, time.UTC)),
		Values: checklistValues(tpl, "")}), http.StatusCreated, nil)
	expect(t, app.do("POST", "/v1/consumption-readings", mock.UserTechA, reading("", 50, 10, 10)), http.StatusCreated, nil)
	expect(t, app.do("POST", "/v1/logbook", mock.UserTechA, domain.CreateLogbookEntryRequest{Text: "Pérdida en la sala de bombas", Pending: true}), http.StatusCreated, nil)

	expect(t, app.do("GET", "/v1/home/today", mock.UserAdminA, nil), http.StatusOK, &h)
	if h.Routines.Done != 2 || h.Routines.Expected != 5 {
		t.Fatalf("rutinas: %+v", h.Routines)
	}
	for _, it := range h.Routines.Items {
		wantDone := it.Type != domain.ControlPoolRoutine && !(it.Type == domain.ControlDailyChecklist && it.Shift == domain.ShiftNight)
		if it.Done != wantDone || (it.Done && (it.RunID == nil || *it.DoneBy != "Carlos Gómez")) {
			t.Fatalf("rutina %s %s: %+v", it.Type, it.Shift, it)
		}
	}
	if !h.Consumption.Done || h.Consumption.ReadingID == nil {
		t.Fatalf("consumo: %+v", h.Consumption)
	}
	if len(h.Alerts.OutOfRange) != 1 || h.Alerts.OutOfRange[0].Key != "temp:C1" || *h.Alerts.OutOfRange[0].NormalMax != 65 {
		t.Fatalf("fuera de rango: %+v", h.Alerts.OutOfRange)
	}
	// las alertas salen del último check list (el de hoy, con el generador apagado)
	if len(h.Alerts.Down) != 1 || h.Alerts.Down[0].Key != "state:GEN" {
		t.Fatalf("equipos caídos: %+v", h.Alerts.Down)
	}
	if h.Logbook.Pending != 1 || len(h.Logbook.Latest) != 1 {
		t.Fatalf("novedades: %+v", h.Logbook)
	}

	// el hotel B no ve nada del A
	var hb domain.HomeToday
	expect(t, app.do("GET", "/v1/home/today", mock.UserTechB, nil), http.StatusOK, &hb)
	if hb.Routines.Done != 0 || hb.Consumption.Done || len(hb.Alerts.Down) != 0 || hb.Logbook.Pending != 0 || hb.Orders.Pending != 1 || hb.Orders.InProgress != 0 {
		t.Fatalf("inicio del hotel B: %+v", hb)
	}
	expect(t, app.do("GET", "/v1/home/today", mock.UserSuperAdmin, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/home/today", "", nil), http.StatusUnauthorized, nil)
}
