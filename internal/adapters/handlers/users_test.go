package handlers_test

import (
	"net/http"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func TestUsersRoles(t *testing.T) {
	app := newTestApp(t)
	for _, u := range []string{mock.UserTechA, mock.UserAppA} {
		expect(t, app.do("GET", "/v1/users", u, nil), http.StatusForbidden, nil)
		expect(t, app.do("POST", "/v1/users", u, domain.CreateUserRequest{Username: "x123", Password: "clave-larga-1", Name: "X", Role: domain.RoleApplicant}), http.StatusForbidden, nil)
		expect(t, app.do("PUT", "/v1/users/"+mock.UserAppA, u, domain.UpdateUserRequest{Name: "X"}), http.StatusForbidden, nil)
		expect(t, app.do("DELETE", "/v1/users/"+mock.UserAppA, u, nil), http.StatusForbidden, nil)
	}
	expect(t, app.do("GET", "/v1/users", "", nil), http.StatusUnauthorized, nil)
	// superadmin tiene que elegir hotel
	expect(t, app.do("GET", "/v1/users", mock.UserSuperAdmin, nil), http.StatusBadRequest, nil)
	var users []domain.User
	expect(t, app.do("GET", "/v1/users", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", mock.HotelB)), http.StatusOK, &users)
	for _, u := range users {
		if !u.InHotel(mock.HotelB) {
			t.Fatalf("usuario de otro hotel: %+v", u)
		}
	}
}

func TestUsersListOnlyOwnHotel(t *testing.T) {
	app := newTestApp(t)
	var users []domain.User
	expect(t, app.do("GET", "/v1/users", mock.UserAdminA, nil), http.StatusOK, &users)
	if len(users) == 0 {
		t.Fatal("lista vacía")
	}
	for _, u := range users {
		if !u.InHotel(mock.HotelA) {
			t.Fatalf("aparece un usuario de otro hotel: %+v", u)
		}
	}

	t.Run("paginado por cursor", func(t *testing.T) {
		rr := app.do("GET", "/v1/users?limit=2", mock.UserAdminA, nil)
		var first []domain.User
		expect(t, rr, http.StatusOK, &first)
		cur := rr.Header().Get("X-Next-Cursor")
		if len(first) != 2 || cur == "" {
			t.Fatalf("primera página: %d cursor=%q", len(first), cur)
		}
		var second []domain.User
		expect(t, app.do("GET", "/v1/users?limit=2&before="+cur, mock.UserAdminA, nil), http.StatusOK, &second)
		if len(second) == 0 || second[0].ID == first[0].ID || second[0].ID == first[1].ID {
			t.Fatalf("segunda página repetida: %+v", second)
		}
	})
}

func TestUsersCreate(t *testing.T) {
	app := newTestApp(t)
	var res domain.CreateUserResponse
	expect(t, app.do("POST", "/v1/users", mock.UserAdminA, domain.CreateUserRequest{
		Username: "Nuevo.Tecnico", Password: "clave-larga-1", Name: "Nuevo Técnico", Role: domain.RoleTechnician,
	}), http.StatusCreated, &res)
	if !res.User.InHotel(mock.HotelA) || res.User.Username != "nuevo.tecnico" || !res.User.MustChangePassword {
		t.Fatalf("usuario creado inesperado: %+v", res.User)
	}
	// el nuevo usuario entra con la contraseña que eligió el admin y tiene que cambiarla
	var login domain.LoginResponse
	expect(t, app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "nuevo.tecnico", Password: "clave-larga-1"}), http.StatusOK, &login)
	if !login.MustChangePassword {
		t.Fatal("debería tener que cambiar la contraseña")
	}

	cases := []struct {
		name string
		req  domain.CreateUserRequest
		code int
	}{
		{"usuario duplicado (sin mayúsculas, otro hotel)", domain.CreateUserRequest{Username: "TECNICO.B", Password: "clave-larga-1", Name: "X", Role: domain.RoleTechnician}, http.StatusConflict},
		{"rol SUPERADMIN no permitido", domain.CreateUserRequest{Username: "otro", Password: "clave-larga-1", Name: "X", Role: domain.RoleSuperAdmin}, http.StatusBadRequest},
		{"contraseña corta", domain.CreateUserRequest{Username: "otro", Password: "123", Name: "X", Role: domain.RoleTechnician}, http.StatusBadRequest},
		{"sin nombre", domain.CreateUserRequest{Username: "otro", Password: "clave-larga-1", Role: domain.RoleTechnician}, http.StatusBadRequest},
		{"usuario con espacios", domain.CreateUserRequest{Username: "con espacio", Password: "clave-larga-1", Name: "X", Role: domain.RoleTechnician}, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, app.do("POST", "/v1/users", mock.UserAdminA, c.req), c.code, nil)
		})
	}
}

func TestUsersUpdateAndDeleteIsolation(t *testing.T) {
	app := newTestApp(t)

	var u domain.User
	expect(t, app.do("PUT", "/v1/auth/users/"+mock.UserTechA, mock.UserAdminA, domain.UpdateUserRequest{Name: "Carlos G.", Cargo: "Jefe de turno"}), http.StatusOK, &u)
	if u.Name != "Carlos G." || u.Cargo != "Jefe de turno" {
		t.Fatalf("no se actualizó: %+v", u)
	}

	// un usuario de otro hotel responde 404 (no 403)
	expect(t, app.do("PUT", "/v1/users/"+mock.UserTechB, mock.UserAdminA, domain.UpdateUserRequest{Name: "Hackeado"}), http.StatusNotFound, nil)
	expect(t, app.do("DELETE", "/v1/users/"+mock.UserTechB, mock.UserAdminA, nil), http.StatusNotFound, nil)

	// no puede cambiar su propio rol ni desactivarse
	expect(t, app.do("PUT", "/v1/users/"+mock.UserAdminA, mock.UserAdminA, domain.UpdateUserRequest{Role: domain.RoleTechnician}), http.StatusForbidden, nil)
	expect(t, app.do("DELETE", "/v1/users/"+mock.UserAdminA, mock.UserAdminA, nil), http.StatusForbidden, nil)

	// DELETE desactiva (el usuario sigue existiendo pero no puede entrar)
	expect(t, app.do("DELETE", "/v1/users/"+mock.UserAppA, mock.UserAdminA, nil), http.StatusOK, nil)
	expect(t, app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "colaborador", Password: testPassword}), http.StatusUnauthorized, nil)
	var users []domain.User
	expect(t, app.do("GET", "/v1/users", mock.UserAdminA, nil), http.StatusOK, &users)
	found := false
	for _, x := range users {
		if x.ID == mock.UserAppA {
			found = !x.Active
		}
	}
	if !found {
		t.Fatal("el usuario desactivado debería seguir en la lista con active=false")
	}

	// reset de contraseña por el admin → tiene que cambiarla
	expect(t, app.do("PUT", "/v1/users/"+mock.UserTechA, mock.UserAdminA, domain.UpdateUserRequest{Password: "reseteada-123"}), http.StatusOK, &u)
	if !u.MustChangePassword {
		t.Fatal("después de un reset tiene que cambiar la contraseña")
	}
}

func TestTechnicians(t *testing.T) {
	app := newTestApp(t)
	var refs []domain.UserRef
	expect(t, app.do("GET", "/v1/technicians", mock.UserTechA, nil), http.StatusOK, &refs)
	for _, r := range refs {
		if r.ID == mock.UserTechB || r.ID == mock.UserAppA || r.ID == mock.UserInactiveA {
			t.Fatalf("no debería aparecer %s", r.ID)
		}
	}
	if len(refs) == 0 {
		t.Fatal("lista vacía")
	}
	expect(t, app.do("GET", "/v1/technicians", mock.UserAppA, nil), http.StatusForbidden, nil)
}
