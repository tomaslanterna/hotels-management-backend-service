package handlers_test

import (
	"net/http"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
)

// Endpoints que todavía no se pasaron a multi-hotel: solo verifican que exigen token.
func TestLegacyEndpointsRequireToken(t *testing.T) {
	app := newTestApp(t)
	for _, path := range []string{"/v1/orders", "/v1/reports/summary", "/v1/reports/recurring"} {
		expect(t, app.do("GET", path, "", nil), http.StatusUnauthorized, nil)
		expect(t, app.do("GET", path, mock.UserAdminA, nil), http.StatusOK, nil)
	}
}
