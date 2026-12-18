package handlers_test

import (
	"net/http"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestHotels(t *testing.T) {
	app := newTestApp(t)

	for _, u := range []string{mock.UserAdminA, mock.UserTechA, mock.UserAppA} {
		expect(t, app.do("GET", "/v1/hotels", u, nil), http.StatusForbidden, nil)
		expect(t, app.do("POST", "/v1/hotels", u, domain.CreateHotelRequest{Name: "X", Slug: "x", TotalRooms: 1}), http.StatusForbidden, nil)
		expect(t, app.do("PATCH", "/v1/hotels/"+mock.HotelA, u, map[string]any{"totalRooms": 1}), http.StatusForbidden, nil)
	}

	var page domain.Page[domain.Hotel]
	expect(t, app.do("GET", "/v1/hotels", mock.UserSuperAdmin, nil), http.StatusOK, &page)
	if len(page.Items) != 2 {
		t.Fatalf("esperados 2 hoteles, obtenidos %d", len(page.Items))
	}

	var h domain.Hotel
	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Hotel Sur", Slug: "hotel-sur", TotalRooms: 30}), http.StatusCreated, &h)
	if h.Timezone != "America/Montevideo" || !h.Active || h.Kitchens != 1 {
		t.Fatalf("hotel creado inesperado: %+v", h)
	}
	// el hotel nuevo trae sus catálogos por defecto
	var sectors []domain.CatalogItem
	expect(t, app.do("GET", "/v1/sectors", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", h.ID)), http.StatusOK, &sectors)
	if len(sectors) == 0 {
		t.Fatal("el hotel nuevo no tiene sectores")
	}

	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Otro", Slug: "hotel-sur", TotalRooms: 3}), http.StatusConflict, nil)
	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Otro", Slug: "Con Espacios", TotalRooms: 3}), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Otro", Slug: "otro", TotalRooms: 0}), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Otro", Slug: "otro", TotalRooms: 3, Timezone: "Marte/Olympus"}), http.StatusBadRequest, nil)

	expect(t, app.do("PATCH", "/v1/hotels/"+h.ID, mock.UserSuperAdmin, map[string]any{"totalRooms": 35}), http.StatusOK, &h)
	if h.TotalRooms != 35 {
		t.Fatalf("no se actualizó: %+v", h)
	}
	// cocinas del hotel (el gas se reparte por cocina): entre 1 y 50
	expect(t, app.do("PATCH", "/v1/hotels/"+h.ID, mock.UserSuperAdmin, map[string]any{"kitchens": 2}), http.StatusOK, &h)
	if h.Kitchens != 2 || h.TotalRooms != 35 {
		t.Fatalf("cocinas: %+v", h)
	}
	expect(t, app.do("PATCH", "/v1/hotels/"+h.ID, mock.UserSuperAdmin, map[string]any{"kitchens": 0}), http.StatusBadRequest, nil)
	expect(t, app.do("POST", "/v1/hotels", mock.UserSuperAdmin, domain.CreateHotelRequest{Name: "Otro", Slug: "otro", TotalRooms: 3, Kitchens: ptr(51)}), http.StatusBadRequest, nil)
	var me domain.MeResponse
	expect(t, app.do("GET", "/v1/auth/me", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", h.ID)), http.StatusOK, &me)
	if me.Hotel == nil || me.Hotel.Kitchens != 2 {
		t.Fatalf("/auth/me sin cocinas: %+v", me.Hotel)
	}
	expect(t, app.do("PATCH", "/v1/hotels/no-existe", mock.UserSuperAdmin, map[string]any{"totalRooms": 35}), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/auth/me", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", "no-existe")), http.StatusNotFound, nil)
}
