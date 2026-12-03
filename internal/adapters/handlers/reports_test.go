package handlers_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
	"time"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

// reportFixture crea 3 órdenes el 10/06 (hora de Montevideo) y resuelve 2:
// una a los 90 minutos y otra a los 150 (promedio 120).
func reportFixture(t *testing.T) *testApp {
	app := newTestApp(t)
	start := time.Date(2026, 6, 10, 13, 0, 0, 0, time.UTC)
	app.setClock(start)
	create := func(loc, ft, desc string) string {
		var res domain.CreateOrderResponse
		expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{Location: loc, FailureType: ft, Description: desc}), http.StatusCreated, &res)
		return res.ID
	}
	o1 := create("Piscina - bomba", "Baño y Fontanería", "Pierde agua")
	o2 := create("Piscina", "Baño y Fontanería", "=HYPERLINK(\"http://x\")")
	create("Cocina", "Iluminación y Electricidad", "Sin luz")
	resolve := func(id string, after time.Duration) {
		app.setClock(start.Add(after))
		expect(t, app.do("PATCH", "/v1/orders/"+id+"/status", mock.UserAdminA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusOK, nil)
	}
	resolve(o1, 90*time.Minute)
	resolve(o2, 150*time.Minute)
	return app
}

func TestReportsFromOrders(t *testing.T) {
	app := reportFixture(t)
	q := "?from=2026-06-10&to=2026-06-10"

	var sum domain.ReportSummary
	expect(t, app.do("GET", "/v1/reports/summary"+q, mock.UserAdminA, nil), http.StatusOK, &sum)
	if sum.TotalIncidents != 3 || sum.TotalIncidentsThisMonth != 3 || sum.ResolvedCount != 2 || sum.OpenCount != 1 ||
		sum.AvgResolutionTimeMinutes != 120 || sum.MostAffectedSector != "Piscina" || sum.ResolutionSuccessRate != "66.7%" ||
		*sum.From != "2026-06-10" || *sum.To != "2026-06-10" {
		t.Fatalf("resumen: %+v", sum)
	}

	var rec []domain.RecurringIncident
	expect(t, app.do("GET", "/v1/reports/recurring"+q, mock.UserAdminA, nil), http.StatusOK, &rec)
	if len(rec) != 2 || rec[0].Title != "Baño y Fontanería" || rec[0].Count != 2 || rec[0].Percentage != 67 ||
		rec[0].CommonLocation != "Piscina" || rec[0].AvgResolutionMinutes != 120 || rec[0].HighlightColor != "RED" || rec[0].FailureTypeID == nil {
		t.Fatalf("recurrentes: %+v", rec)
	}
	if rec[1].AvgResolutionMinutes != 0 || rec[1].HighlightColor != "YELLOW" {
		t.Fatalf("recurrente 2: %+v", rec[1])
	}

	var sectors []domain.SectorDistribution
	expect(t, app.do("GET", "/v1/reports/sectors"+q, mock.UserAdminA, nil), http.StatusOK, &sectors)
	if len(sectors) != 2 || sectors[0].Sector != "Piscina" || sectors[0].Percentage != 67 || sectors[1].Percentage != 33 {
		t.Fatalf("sectores: %+v", sectors)
	}

	// el día anterior (hora local) no tiene órdenes; "all" incluye las de prueba
	expect(t, app.do("GET", "/v1/reports/summary?from=2026-06-09&to=2026-06-09", mock.UserAdminA, nil), http.StatusOK, &sum)
	if sum.TotalIncidents != 0 || sum.ResolutionSuccessRate != "0.0%" || sum.MostAffectedSector != "Sin datos de sector" {
		t.Fatalf("día sin órdenes: %+v", sum)
	}
	expect(t, app.do("GET", "/v1/reports/summary?timeframe=all", mock.UserAdminA, nil), http.StatusOK, &sum)
	if sum.TotalIncidents != 5 || sum.From != nil {
		t.Fatalf("todo: %+v", sum)
	}
	expect(t, app.do("GET", "/v1/reports/summary?timeframe=today", mock.UserAdminA, nil), http.StatusOK, &sum)
	if sum.TotalIncidents != 3 {
		t.Fatalf("hoy: %+v", sum)
	}

	// aislamiento, permisos y validación
	expect(t, app.do("GET", "/v1/reports/summary?timeframe=all", mock.UserAdminB, nil), http.StatusOK, &sum)
	if sum.TotalIncidents != 1 {
		t.Fatalf("hotel B: %+v", sum)
	}
	expect(t, app.do("GET", "/v1/reports/summary", mock.UserTechA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/reports/recurring", mock.UserAppA, nil), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/reports/summary?timeframe=decada", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/reports/summary?from=2026-06-11&to=2026-06-10", mock.UserAdminA, nil), http.StatusBadRequest, nil)
	expect(t, app.do("GET", "/v1/reports/sectors?to=junio", mock.UserAdminA, nil), http.StatusBadRequest, nil)
}

func TestReportExport(t *testing.T) {
	app := reportFixture(t)
	rr := app.do("POST", "/v1/reports/export", mock.UserAdminA, domain.ExportReportRequest{
		From: "2026-06-10", To: "2026-06-10", Status: "ALL", Priority: "ALL", Location: "ALL", FailureType: "ALL", Format: "csv"})
	if rr.Code != http.StatusOK || !strings.HasPrefix(rr.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv: %d %s", rr.Code, rr.Body.String())
	}
	rows, err := csv.NewReader(rr.Body).ReadAll()
	if err != nil || len(rows) != 4 || rows[0][0] != "Número" {
		t.Fatalf("csv inválido: %v %v", err, rows)
	}
	injected := false
	for _, r := range rows[1:] {
		if strings.HasPrefix(r[8], "'=HYPERLINK") {
			injected = true
		}
		if strings.HasPrefix(r[8], "=") {
			t.Fatal("una celda empieza con =")
		}
		if r[1] != "2026-06-10 10:00" {
			t.Fatalf("fecha en hora local: %q", r[1])
		}
	}
	if !injected {
		t.Fatal("falta la descripción escapada")
	}

	var orders []domain.Order
	expect(t, app.do("POST", "/v1/reports/export", mock.UserAdminA, domain.ExportReportRequest{DateRange: "all", Status: "RESOLVED"}), http.StatusOK, &orders)
	if len(orders) != 2 {
		t.Fatalf("resueltas: %d", len(orders))
	}
	expect(t, app.do("POST", "/v1/reports/export", mock.UserAdminA, domain.ExportReportRequest{DateRange: "all", Status: "CUALQUIERA"}), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/reports/export", mock.UserTechA, domain.ExportReportRequest{}), http.StatusForbidden, nil)
	expect(t, app.do("POST", "/v1/reports/export", mock.UserAdminB, domain.ExportReportRequest{DateRange: "all"}), http.StatusOK, &orders)
	for _, o := range orders {
		if o.ID != mock.OrderB1 {
			t.Fatalf("el hotel B exporta una orden ajena: %s", o.ID)
		}
	}
}
