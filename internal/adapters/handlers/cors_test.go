package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Sin CORS_ALLOWED_ORIGINS se aceptan el front en Vercel y la app Capacitor,
// pero no cualquier origen ni cualquier proyecto de Vercel.
func TestCORSDefaultOrigins(t *testing.T) {
	app := newTestApp(t)
	cases := map[string]bool{
		"http://localhost:3000":                        true,
		"https://hotels-management-web-app.vercel.app": true,
		"capacitor://localhost":                        true,
		"http://localhost":                             true,
		"https://localhost":                            true,
		"https://evil.vercel.app":                      false,
		"https://example.com":                          false,
	}
	for origin, allowed := range cases {
		req := httptest.NewRequest(http.MethodOptions, "/v1/orders", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		req.Header.Set("Access-Control-Request-Headers", "Authorization")
		rr := httptest.NewRecorder()
		app.router.ServeHTTP(rr, req)
		got := rr.Header().Get("Access-Control-Allow-Origin") == origin
		if got != allowed {
			t.Errorf("origen %s: permitido=%v, se esperaba %v", origin, got, allowed)
		}
	}
}
