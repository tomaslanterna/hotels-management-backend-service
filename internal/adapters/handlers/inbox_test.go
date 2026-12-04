package handlers_test

import (
	"net/http"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

func inbox(t *testing.T, app *testApp, user string) domain.Inbox {
	t.Helper()
	var in domain.Inbox
	expect(t, app.do("GET", "/v1/notifications", user, nil), http.StatusOK, &in)
	return in
}

// Solo los técnicos aparecen para asignar y se pueden asignar; un admin
// puede quedar asignado solo si se la toma él mismo.
func TestAssignOnlyTechnicians(t *testing.T) {
	app := newTestApp(t)

	var refs []domain.UserRef
	expect(t, app.do("GET", "/v1/technicians", mock.UserAdminA, nil), http.StatusOK, &refs)
	if len(refs) == 0 {
		t.Fatal("lista vacía")
	}
	for _, r := range refs {
		if r.Role != domain.RoleTechnician {
			t.Fatalf("en la lista aparece alguien que no es técnico: %+v", r)
		}
	}

	// otro admin del hotel: no se le puede asignar una orden
	var other domain.User
	expect(t, app.do("POST", "/v1/users", mock.UserAdminA, domain.CreateUserRequest{
		Username: "otro.admin", Password: "una-clave-larga", Name: "Otro Admin", Role: domain.RoleAdmin,
	}), http.StatusCreated, &other)
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAdminA, domain.UpdateOrderRequest{AssignedToID: &other.ID}), http.StatusBadRequest, nil)
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserAdminA,
		domain.UpdateOrderStatusRequest{Status: "IN_PROGRESS", OperatorName: "Otro Admin"}), http.StatusBadRequest, nil)

	// a un técnico sí
	tech := mock.UserTechA
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAdminA, domain.UpdateOrderRequest{AssignedToID: &tech}), http.StatusOK, nil)

	// el admin se la toma él mismo al pasarla a «En proceso»
	self := mock.UserAdminA
	var res struct{ Order domain.Order }
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserAdminA,
		domain.UpdateOrderStatusRequest{Status: "IN_PROGRESS", AssignedToID: &self}), http.StatusOK, &res)
	if res.Order.AssignedToID == nil || *res.Order.AssignedToID != mock.UserAdminA {
		t.Fatalf("asignada a: %+v", res.Order.AssignedToID)
	}
}

func TestInboxOrderResolvedAndAssigned(t *testing.T) {
	app := newTestApp(t)

	// el admin le asigna la orden de Ana al técnico: aviso para el técnico
	tech := mock.UserTechA
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAdminA, domain.UpdateOrderRequest{AssignedToID: &tech}), http.StatusOK, nil)
	in := inbox(t, app, mock.UserTechA)
	if in.UnreadCount != 1 || len(in.Items) != 1 || in.Items[0].Type != domain.InboxOrderAssigned ||
		in.Items[0].OrderID == nil || *in.Items[0].OrderID != mock.OrderA1 || in.Items[0].ReadAt != nil {
		t.Fatalf("avisos del técnico: %+v", in)
	}

	// el técnico la resuelve: aviso para Ana (quien la cargó), no para él
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserTechA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusOK, nil)
	ana := inbox(t, app, mock.UserAppA)
	if ana.UnreadCount != 1 || len(ana.Items) != 1 || ana.Items[0].Type != domain.InboxOrderResolved {
		t.Fatalf("avisos de Ana: %+v", ana)
	}
	if got := inbox(t, app, mock.UserTechA); got.UnreadCount != 1 || len(got.Items) != 1 {
		t.Fatalf("el técnico no debería recibir aviso de su propia resolución: %+v", got)
	}

	// otro hotel no ve nada y no puede marcar los avisos de Ana
	if b := inbox(t, app, mock.UserAppB); len(b.Items) != 0 || b.UnreadCount != 0 {
		t.Fatalf("hotel B: %+v", b)
	}
	var uc domain.UnreadCount
	expect(t, app.do("POST", "/v1/notifications/read", mock.UserAppB, domain.MarkNotificationsReadRequest{IDs: []string{ana.Items[0].ID}}), http.StatusOK, &uc)
	if again := inbox(t, app, mock.UserAppA); again.UnreadCount != 1 {
		t.Fatalf("otro usuario marcó un aviso ajeno: %+v", again)
	}

	// Ana lo marca como leído
	expect(t, app.do("POST", "/v1/notifications/read", mock.UserAppA, domain.MarkNotificationsReadRequest{IDs: []string{ana.Items[0].ID}}), http.StatusOK, &uc)
	if uc.UnreadCount != 0 {
		t.Fatalf("sin leer: %d", uc.UnreadCount)
	}
	if again := inbox(t, app, mock.UserAppA); again.Items[0].ReadAt == nil {
		t.Fatalf("no quedó leído: %+v", again.Items[0])
	}

	// marcar todas (sin ids) y validaciones
	expect(t, app.do("POST", "/v1/notifications/read", mock.UserTechA, domain.MarkNotificationsReadRequest{}), http.StatusOK, &uc)
	if uc.UnreadCount != 0 {
		t.Fatalf("técnico sin leer: %d", uc.UnreadCount)
	}
	expect(t, app.do("POST", "/v1/notifications/read", mock.UserTechA, domain.MarkNotificationsReadRequest{IDs: []string{"no-es-uuid"}}), http.StatusBadRequest, nil)
}

// Quien resuelve su propia orden no recibe aviso.
func TestInboxNoSelfNotice(t *testing.T) {
	app := newTestApp(t)
	var created domain.Order
	expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Cocina", Description: "Pierde la canilla"}), http.StatusCreated, &created)
	expect(t, app.do("PATCH", "/v1/orders/"+created.ID+"/status", mock.UserTechA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusOK, nil)
	if in := inbox(t, app, mock.UserTechA); len(in.Items) != 0 {
		t.Fatalf("aviso a sí mismo: %+v", in)
	}
}
