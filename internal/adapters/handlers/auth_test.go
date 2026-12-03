package handlers_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/adapters/security"
	"hotels-management-backend-service/internal/core/domain"
)

func TestLogin(t *testing.T) {
	app := newTestApp(t)

	t.Run("credenciales correctas devuelven JWT con hotel y rol", func(t *testing.T) {
		var res domain.LoginResponse
		expect(t, app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "ADMIN", Password: testPassword}), http.StatusOK, &res)
		if res.User.ID != mock.UserAdminA || res.Token == "" || res.MustChangePassword {
			t.Fatalf("login inesperado: %+v", res)
		}
		claims, err := app.tokens.Parse(res.Token)
		if err != nil || claims.UserID != mock.UserAdminA || claims.HotelID != mock.HotelA || claims.Role != domain.RoleAdmin {
			t.Fatalf("claims inesperados: %+v %v", claims, err)
		}
		if d := time.Until(res.ExpiresAt); d < 11*time.Hour || d > 13*time.Hour {
			t.Fatalf("vencimiento inesperado: %v", res.ExpiresAt)
		}
	})

	cases := []struct {
		name, user, pwd string
		code            int
	}{
		{"contraseña incorrecta", "admin", "otra-cosa-123", http.StatusUnauthorized},
		{"usuario inexistente", "nadie", testPassword, http.StatusUnauthorized},
		{"usuario desactivado", "ex", testPassword, http.StatusUnauthorized},
		{"faltan datos", "admin", "", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rr := app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: c.user, Password: c.pwd})
			expect(t, rr, c.code, nil)
			if strings.Contains(rr.Body.String(), "token") && c.code != http.StatusOK {
				t.Fatalf("no debería devolver token: %s", rr.Body.String())
			}
		})
	}

	t.Run("JSON inválido", func(t *testing.T) {
		expect(t, app.do("POST", "/v1/auth/login", "", "{no es json"), http.StatusBadRequest, nil)
	})

	t.Run("hotel desactivado", func(t *testing.T) {
		app := newTestApp(t)
		expect(t, app.do("PATCH", "/v1/hotels/"+mock.HotelB, mock.UserSuperAdmin, map[string]any{"active": false}), http.StatusOK, nil)
		rr := app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "admin.b", Password: testPassword})
		expect(t, rr, http.StatusUnauthorized, nil)
		if errorCode(t, rr) != "HOTEL_INACTIVE" {
			t.Fatalf("código inesperado: %s", rr.Body.String())
		}
	})
}

func TestTokenValidation(t *testing.T) {
	app := newTestApp(t)

	t.Run("sin token → 401 (ya no hay usuario por defecto)", func(t *testing.T) {
		rr := app.do("GET", "/v1/auth/me", "", nil)
		expect(t, rr, http.StatusUnauthorized, nil)
		if errorCode(t, rr) != "TOKEN_MISSING" {
			t.Fatalf("código inesperado: %s", rr.Body.String())
		}
	})

	t.Run("token viejo mock-jwt-token → 401", func(t *testing.T) {
		rr := app.do("GET", "/v1/orders", "", nil, withHeader("Authorization", "Bearer mock-jwt-token-usr-admin"))
		expect(t, rr, http.StatusUnauthorized, nil)
	})

	t.Run("token firmado con otro secreto → 401", func(t *testing.T) {
		other, _ := security.NewJWTService("otro-secreto-de-al-menos-32-caracteres", time.Hour, nil)
		tk, _, _ := other.Issue(domain.TokenClaims{UserID: mock.UserAdminA, HotelID: mock.HotelA, Role: domain.RoleAdmin})
		rr := app.do("GET", "/v1/auth/me", "", nil, withHeader("Authorization", "Bearer "+tk))
		expect(t, rr, http.StatusUnauthorized, nil)
		if errorCode(t, rr) != "TOKEN_INVALID" {
			t.Fatalf("código inesperado: %s", rr.Body.String())
		}
	})

	t.Run("token con alg none → 401", func(t *testing.T) {
		// header {"alg":"none","typ":"JWT"} + claims sin firma
		tk := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiJ1c3ItYWRtaW4tYSIsInJvbGUiOiJBRE1JTiIsImlzcyI6InNpZ2VtYS1hcGkiLCJleHAiOjQxMDI0NDQ4MDB9."
		expect(t, app.do("GET", "/v1/auth/me", "", nil, withHeader("Authorization", "Bearer "+tk)), http.StatusUnauthorized, nil)
	})

	t.Run("token vencido → 401 TOKEN_EXPIRED", func(t *testing.T) {
		app := newTestApp(t)
		tk := app.token(mock.UserAdminA)
		app.clock.Advance(13 * time.Hour)
		rr := app.do("GET", "/v1/auth/me", "", nil, withHeader("Authorization", "Bearer "+tk))
		expect(t, rr, http.StatusUnauthorized, nil)
		if errorCode(t, rr) != "TOKEN_EXPIRED" {
			t.Fatalf("código inesperado: %s", rr.Body.String())
		}
	})

	t.Run("usuario desactivado después de loguearse → 401", func(t *testing.T) {
		app := newTestApp(t)
		app.token(mock.UserTechA)
		expect(t, app.do("DELETE", "/v1/users/"+mock.UserTechA, mock.UserAdminA, nil), http.StatusOK, nil)
		expect(t, app.do("GET", "/v1/auth/me", mock.UserTechA, nil), http.StatusUnauthorized, nil)
	})
}

func TestMe(t *testing.T) {
	app := newTestApp(t)
	var me domain.MeResponse
	expect(t, app.do("GET", "/v1/auth/me", mock.UserTechA, nil), http.StatusOK, &me)
	if me.ID != mock.UserTechA || me.Hotel == nil || me.Hotel.ID != mock.HotelA || me.Hotel.TotalRooms != 92 {
		t.Fatalf("me inesperado: %+v hotel=%+v", me.User, me.Hotel)
	}

	var super domain.MeResponse
	expect(t, app.do("GET", "/v1/auth/me", mock.UserSuperAdmin, nil), http.StatusOK, &super)
	if super.Hotel != nil {
		t.Fatalf("superadmin sin X-Hotel-Id no tiene hotel: %+v", super.Hotel)
	}
	expect(t, app.do("GET", "/v1/auth/me", mock.UserSuperAdmin, nil, withHeader("X-Hotel-Id", mock.HotelB)), http.StatusOK, &super)
	if super.Hotel == nil || super.Hotel.ID != mock.HotelB {
		t.Fatalf("superadmin con X-Hotel-Id: %+v", super.Hotel)
	}
}

func TestChangePassword(t *testing.T) {
	app := newTestApp(t)

	t.Run("contraseña temporal: solo /me y change-password", func(t *testing.T) {
		rr := app.do("GET", "/v1/orders", mock.UserMustChange, nil)
		expect(t, rr, http.StatusForbidden, nil)
		if errorCode(t, rr) != "PASSWORD_CHANGE_REQUIRED" {
			t.Fatalf("código inesperado: %s", rr.Body.String())
		}
		expect(t, app.do("GET", "/v1/auth/me", mock.UserMustChange, nil), http.StatusOK, nil)
	})

	t.Run("validaciones", func(t *testing.T) {
		expect(t, app.do("POST", "/v1/auth/change-password", mock.UserMustChange,
			domain.ChangePasswordRequest{CurrentPassword: "incorrecta-1", NewPassword: "nueva-clave-1"}), http.StatusBadRequest, nil)
		expect(t, app.do("POST", "/v1/auth/change-password", mock.UserMustChange,
			domain.ChangePasswordRequest{CurrentPassword: testPassword, NewPassword: "corta"}), http.StatusBadRequest, nil)
	})

	t.Run("cambio correcto devuelve un token nuevo sin la marca", func(t *testing.T) {
		var res domain.LoginResponse
		expect(t, app.do("POST", "/v1/auth/change-password", mock.UserMustChange,
			domain.ChangePasswordRequest{CurrentPassword: testPassword, NewPassword: "nueva-clave-1"}), http.StatusOK, &res)
		if res.MustChangePassword || res.Token == "" {
			t.Fatalf("respuesta inesperada: %+v", res)
		}
		expect(t, app.do("GET", "/v1/orders", "", nil, withHeader("Authorization", "Bearer "+res.Token)), http.StatusOK, nil)
		expect(t, app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "nuevo", Password: "nueva-clave-1"}), http.StatusOK, nil)
		expect(t, app.do("POST", "/v1/auth/login", "", domain.LoginRequest{Username: "nuevo", Password: testPassword}), http.StatusUnauthorized, nil)
	})
}

func TestUpdateProfile(t *testing.T) {
	app := newTestApp(t)
	var res struct{ User domain.User }
	expect(t, app.do("PUT", "/v1/profile", mock.UserAppA, domain.UpdateProfileRequest{Name: "Ana L."}), http.StatusOK, &res)
	if res.User.ID != mock.UserAppA || res.User.Name != "Ana L." {
		t.Fatalf("perfil inesperado: %+v", res.User)
	}
	expect(t, app.do("PUT", "/v1/profile", mock.UserAppA, domain.UpdateProfileRequest{AvatarURL: "javascript:alert(1)"}), http.StatusBadRequest, nil)
	expect(t, app.do("PUT", "/v1/profile", "", domain.UpdateProfileRequest{Name: "x"}), http.StatusUnauthorized, nil)
}
