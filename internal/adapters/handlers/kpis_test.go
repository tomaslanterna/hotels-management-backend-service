package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestReportKPIs(t *testing.T) {
	app := reportFixture(t) // 3 órdenes el 10/06; 2 resueltas a los 90 y 150 minutos
	start := time.Date(2026, 6, 10, 13, 0, 0, 0, time.UTC)

	// una habitación queda fuera de servicio desde el inicio (sigue abierta)
	app.setClock(start)
	yes := true
	var res domain.CreateOrderResponse
	expect(t, app.do("POST", "/v1/orders", mock.UserAdminA, domain.CreateOrderRequest{
		Location: "Habitación - 101", FailureType: "Baño y Fontanería", Description: "Se inundó el baño", RoomOutOfService: yes,
	}), http.StatusCreated, &res)
	if res.Order == nil || !res.Order.RoomOutOfService {
		t.Fatalf("la orden no quedó con la habitación fuera de servicio: %+v", res.Order)
	}
	app.setClock(start.Add(3 * time.Hour))

	q := "?from=2026-06-10&to=2026-06-10"
	var k domain.KPIReport
	expect(t, app.do("GET", "/v1/reports/kpis"+q, mock.UserAdminA, nil), http.StatusOK, &k)
	v := k.Current
	if v.Created != 4 || v.Resolved != 2 || v.Backlog != 2 || k.Rooms != 92 || k.Granularity != "day" || len(k.Series) != 1 {
		t.Fatalf("kpis: %+v", k)
	}
	if v.MTTRMedianMinutes == nil || *v.MTTRMedianMinutes != 120 || v.ResponseMedianMinutes == nil || *v.ResponseMedianMinutes != 120 {
		t.Fatalf("tiempos: %+v", v)
	}
	if v.OOORoomHours != 3 || v.OOOPercent == nil {
		t.Fatalf("fuera de servicio: %+v", v)
	}
	if k.PrevFrom != "2026-06-09" || k.PrevTo != "2026-06-09" || k.Previous.Created != 0 {
		t.Fatalf("anterior: %+v", k)
	}

	// solo ADMIN; otro hotel no ve estas órdenes
	expect(t, app.do("GET", "/v1/reports/kpis"+q, mock.UserTechA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/reports/kpis"+q, mock.UserAppA, nil), http.StatusForbidden, nil)
	var b domain.KPIReport
	expect(t, app.do("GET", "/v1/reports/kpis"+q, mock.UserAdminB, nil), http.StatusOK, &b)
	if b.Current.Created != 0 || b.Current.OOORoomHours != 0 || len(b.Recurring) != 0 {
		t.Fatalf("hotel B ve datos de A: %+v", b.Current)
	}

	// período: hace falta inicio y como máximo un año
	expect(t, app.do("GET", "/v1/reports/kpis?timeframe=all", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/reports/kpis?from=2025-01-01&to=2026-06-10", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/reports/kpis?timeframe=week", mock.UserAdminA, nil), http.StatusOK, nil)
}

// Solo mantenimiento marca la habitación fuera de servicio; al cambiarlo queda en el historial.
func TestOrderRoomOutOfService(t *testing.T) {
	app := newTestApp(t)
	expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{
		Location: "Habitación - 202", Description: "No anda la ducha", RoomOutOfService: true,
	}), http.StatusForbidden, nil)

	var res domain.CreateOrderResponse
	expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{
		Location: "Habitación - 202", Description: "No anda la ducha",
	}), http.StatusCreated, &res)
	yes := true
	expect(t, app.do("PUT", "/v1/orders/"+res.ID, mock.UserAppA, domain.UpdateOrderRequest{RoomOutOfService: &yes}), http.StatusForbidden, nil)

	var o domain.Order
	expect(t, app.do("PUT", "/v1/orders/"+res.ID, mock.UserTechA, domain.UpdateOrderRequest{RoomOutOfService: &yes}), http.StatusOK, &o)
	if !o.RoomOutOfService {
		t.Fatalf("no quedó fuera de servicio: %+v", o)
	}
	var events []domain.OrderEvent
	expect(t, app.do("GET", "/v1/orders/"+res.ID+"/events", mock.UserTechA, nil), http.StatusOK, &events)
	found := false
	for _, e := range events {
		if e.Kind == domain.EventEdited && e.Comment != nil && *e.Comment == "Cambió habitación fuera de servicio" {
			found = true
		}
	}
	if !found {
		t.Fatalf("falta el evento en el historial: %+v", events)
	}
	// otro hotel: 404
	expect(t, app.do("PUT", "/v1/orders/"+res.ID, mock.UserAdminB, domain.UpdateOrderRequest{RoomOutOfService: &yes}), http.StatusNotFound, nil)
}
