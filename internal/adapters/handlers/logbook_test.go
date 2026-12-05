package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestLogbook(t *testing.T) {
	app := newTestApp(t)
	app.setClock(time.Date(2026, 6, 10, 15, 0, 0, 0, time.UTC))

	id := uuid.NewString()
	req := domain.CreateLogbookEntryRequest{
		ID: id, Sector: "piscina", Place: ptr("  borde norte "), Text: "Se cambió la bomba de recirculación",
		StartTime: ptr("09:15"), EndTime: ptr("10:40"), Pending: true, PendingNote: ptr("Falta probar el filtro"),
	}
	var e domain.LogbookEntry
	expect(t, app.do("POST", "/v1/logbook", mock.UserTechA, req), http.StatusCreated, &e)
	if e.ID != id || e.Sector == nil || *e.Sector != "Piscina" || e.Location != "Piscina - borde norte" || !e.Pending ||
		*e.StartTime != "09:15" || e.LocalDate != "2026-06-10" || e.AuthorName != "Carlos Gómez" || e.Photos == nil {
		t.Fatalf("novedad: %+v", e)
	}
	// reintento: 200 y la misma novedad
	expect(t, app.do("POST", "/v1/logbook", mock.UserTechA, req), http.StatusOK, nil)
	// el mismo id en otro hotel
	rr := app.do("POST", "/v1/logbook", mock.UserTechB, domain.CreateLogbookEntryRequest{ID: id, Text: "x"})
	expect(t, rr, http.StatusConflict, nil)

	// una sin pendiente, más vieja
	old := domain.CreateLogbookEntryRequest{ID: uuid.NewString(), Text: "Ronda sin novedades", PendingNote: ptr("se ignora"),
		OccurredAt: ptr(time.Date(2026, 6, 9, 23, 0, 0, 0, time.UTC))}
	var o domain.LogbookEntry
	expect(t, app.do("POST", "/v1/logbook", mock.UserAdminA, old), http.StatusCreated, &o)
	if o.Pending || o.PendingNote != nil || o.LocalDate != "2026-06-09" || o.Location != "" {
		t.Fatalf("novedad sin pendiente: %+v", o)
	}

	var page domain.Page[domain.LogbookEntry]
	expect(t, app.do("GET", "/v1/logbook", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 2 || page.Items[0].ID != id {
		t.Fatalf("listado: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/logbook?pending=true", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].ID != id {
		t.Fatalf("pendientes: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/logbook?sector=Piscina", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 {
		t.Fatalf("por sector: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/logbook?sector=Inexistente", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 0 {
		t.Fatal("sector inexistente")
	}
	expect(t, app.do("GET", "/v1/logbook?from=2026-06-09&to=2026-06-09", mock.UserAdminA, nil), http.StatusOK, &page)
	if len(page.Items) != 1 || page.Items[0].ID != o.ID {
		t.Fatalf("por fecha: %+v", page.Items)
	}
	expect(t, app.do("GET", "/v1/logbook?limit=1", mock.UserAdminA, nil), http.StatusOK, &page)
	next := page.NextCursor
	var page2 domain.Page[domain.LogbookEntry]
	expect(t, app.do("GET", "/v1/logbook?limit=1&before="+next, mock.UserAdminA, nil), http.StatusOK, &page2)
	if next == "" || len(page2.Items) != 1 || page2.Items[0].ID != o.ID || page2.NextCursor != "" {
		t.Fatalf("paginado: %q %+v", next, page2)
	}
	expect(t, app.do("GET", "/v1/logbook?pending=quizas", mock.UserAdminA, nil), http.StatusBadRequest, nil)

	// aislamiento
	expect(t, app.do("GET", "/v1/logbook/"+id, mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, app.do("PATCH", "/v1/logbook/"+id+"/resolve", mock.UserTechB, nil), http.StatusNotFound, nil)
	expect(t, uploadTo(app, "/v1/logbook/"+id+"/attachments", mock.UserTechB), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/logbook", mock.UserTechB, nil), http.StatusOK, &page)
	if len(page.Items) != 0 {
		t.Fatal("el hotel B ve novedades del A")
	}

	// fotos y resolver
	expect(t, uploadTo(app, "/v1/logbook/"+id+"/attachments", mock.UserTechA), http.StatusCreated, nil)
	expect(t, app.do("PATCH", "/v1/logbook/"+id+"/resolve", mock.UserAdminA, map[string]string{"note": "Filtro OK"}), http.StatusOK, &e)
	if e.Pending || e.ResolvedAt == nil || *e.ResolvedByName != "Juan Pérez" || *e.ResolutionNote != "Filtro OK" || len(e.Photos) != 1 {
		t.Fatalf("resuelta: %+v", e)
	}
	rr = app.do("PATCH", "/v1/logbook/"+id+"/resolve", mock.UserAdminA, nil)
	expect(t, rr, http.StatusConflict, nil)
	if errorCode(t, rr) != "NOT_PENDING" {
		t.Fatalf("código: %s", errorCode(t, rr))
	}
}

func TestLogbookValidationAndRoles(t *testing.T) {
	app := newTestApp(t)
	var sectorsB []domain.CatalogItem
	expect(t, app.do("GET", "/v1/sectors", mock.UserAdminB, nil), http.StatusOK, &sectorsB)
	for name, req := range map[string]domain.CreateLogbookEntryRequest{
		"sin texto":          {Text: "  "},
		"hora inválida":      {Text: "x", StartTime: ptr("25:00")},
		"sector inexistente": {Text: "x", Sector: "Marte"},
		"sector de otro":     {Text: "x", SectorID: &sectorsB[0].ID},
		"id inválido":        {ID: "1", Text: "x"},
		"fecha futura":       {Text: "x", OccurredAt: ptr(time.Now().Add(time.Hour))},
		"fecha vieja":        {Text: "x", OccurredAt: ptr(time.Now().Add(-31 * 24 * time.Hour))},
	} {
		if code := app.do("POST", "/v1/logbook", mock.UserTechA, req).Code; code != http.StatusBadRequest {
			t.Errorf("%s: esperado 400, obtenido %d", name, code)
		}
	}
	expect(t, app.do("POST", "/v1/logbook", mock.UserAppA, domain.CreateLogbookEntryRequest{Text: "x"}), http.StatusForbidden, nil)
	expect(t, app.do("GET", "/v1/logbook", "", nil), http.StatusUnauthorized, nil)
	// sin id lo genera el servidor
	var e domain.LogbookEntry
	expect(t, app.do("POST", "/v1/logbook", mock.UserTechA, domain.CreateLogbookEntryRequest{Text: "Corte de luz 5 min"}), http.StatusCreated, &e)
	if _, err := uuid.Parse(e.ID); err != nil {
		t.Fatalf("id: %q", e.ID)
	}

	// El solicitante lee el libro de su hotel (solo lectura)
	var page domain.Page[domain.LogbookEntry]
	expect(t, app.do("GET", "/v1/logbook", mock.UserAppA, nil), http.StatusOK, &page)
	found := false
	for _, it := range page.Items {
		found = found || it.ID == e.ID
	}
	if !found {
		t.Fatalf("el solicitante no ve la novedad %s", e.ID)
	}
	expect(t, app.do("GET", "/v1/logbook/"+e.ID, mock.UserAppA, nil), http.StatusOK, nil)
	expect(t, app.do("PATCH", "/v1/logbook/"+e.ID+"/resolve", mock.UserAppA, domain.ResolveLogbookEntryRequest{}), http.StatusForbidden, nil)
	expect(t, uploadTo(app, "/v1/logbook/"+e.ID+"/attachments", mock.UserAppA), http.StatusForbidden, nil)
	// ... y no ve las de otro hotel
	expect(t, app.do("GET", "/v1/logbook/"+e.ID, mock.UserAppB, nil), http.StatusNotFound, nil)
	var pageB domain.Page[domain.LogbookEntry]
	expect(t, app.do("GET", "/v1/logbook", mock.UserAppB, nil), http.StatusOK, &pageB)
	for _, it := range pageB.Items {
		if it.ID == e.ID {
			t.Fatal("el solicitante de B ve una novedad de A")
		}
	}
}
