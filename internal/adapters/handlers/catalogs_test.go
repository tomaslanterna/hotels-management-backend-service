package handlers_test

import (
	"net/http"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestFilters(t *testing.T) {
	app := newTestApp(t)
	var f domain.FiltersResponse
	expect(t, app.do("GET", "/v1/filters", mock.UserAppA, nil), http.StatusOK, &f)
	if len(f.StatusOptions) != 4 || len(f.PriorityOptions) != 3 || len(f.LocationOptions) == 0 || len(f.FailureTypeOptions) == 0 {
		t.Fatalf("filtros incompletos: %+v", f)
	}
	hasRejected := false
	for _, o := range f.StatusOptions {
		hasRejected = hasRejected || o.Value == "REJECTED"
	}
	if !hasRejected {
		t.Fatal("falta REJECTED")
	}
	for _, o := range f.LocationOptions {
		if o.ID == "" || o.Value != o.Label {
			t.Fatalf("opción de sector inesperada: %+v", o)
		}
	}
	expect(t, app.do("GET", "/v1/filters", "", nil), http.StatusUnauthorized, nil)
}

func TestCatalogsWriteAndIsolation(t *testing.T) {
	app := newTestApp(t)
	name := "Lavandería"

	expect(t, app.do("POST", "/v1/sectors", mock.UserTechA, domain.CatalogItemRequest{Name: &name}), http.StatusForbidden, nil)

	var created domain.CatalogItem
	expect(t, app.do("POST", "/v1/sectors", mock.UserAdminA, domain.CatalogItemRequest{Name: &name}), http.StatusCreated, &created)
	expect(t, app.do("POST", "/v1/sectors", mock.UserAdminA, domain.CatalogItemRequest{Name: ptr("LAVANDERÍA")}), http.StatusConflict, nil)
	expect(t, app.do("POST", "/v1/sectors", mock.UserAdminA, domain.CatalogItemRequest{Name: ptr("  ")}), http.StatusBadRequest, nil)

	// el hotel B no ve el sector nuevo del A, ni puede editarlo
	var sectorsB []domain.CatalogItem
	expect(t, app.do("GET", "/v1/sectors", mock.UserTechB, nil), http.StatusOK, &sectorsB)
	for _, s := range sectorsB {
		if s.ID == created.ID {
			t.Fatal("el hotel B ve un sector del hotel A")
		}
	}
	expect(t, app.do("PATCH", "/v1/sectors/"+created.ID, mock.UserAdminB, domain.CatalogItemRequest{Name: ptr("x")}), http.StatusNotFound, nil)

	// desactivar lo saca de los filtros
	off := false
	expect(t, app.do("PATCH", "/v1/sectors/"+created.ID, mock.UserAdminA, domain.CatalogItemRequest{Active: &off}), http.StatusOK, nil)
	var f domain.FiltersResponse
	expect(t, app.do("GET", "/v1/filters", mock.UserAdminA, nil), http.StatusOK, &f)
	for _, o := range f.LocationOptions {
		if o.ID == created.ID {
			t.Fatal("un sector inactivo no debería aparecer en los filtros")
		}
	}

	var ft domain.CatalogItem
	expect(t, app.do("POST", "/v1/failure-types", mock.UserAdminA, domain.CatalogItemRequest{Name: ptr("Gas")}), http.StatusCreated, &ft)
	expect(t, app.do("GET", "/v1/failure-types", mock.UserAppA, nil), http.StatusOK, nil)
}

func ptr[T any](v T) *T { return &v }
