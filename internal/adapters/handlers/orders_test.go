package handlers_test

import (
	"bytes"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
)

// pngBytes es un PNG mínimo válido (1x1).
var pngBytes, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

func TestOrdersListIsolation(t *testing.T) {
	app := newTestApp(t)

	var a []domain.Order
	expect(t, app.do("GET", "/v1/orders", mock.UserAdminA, nil), http.StatusOK, &a)
	if len(a) != 2 {
		t.Fatalf("hotel A tiene 2 órdenes, obtenidas %d", len(a))
	}
	for _, o := range a {
		if o.ID == mock.OrderB1 {
			t.Fatal("el hotel A ve una orden del hotel B")
		}
	}
	// orden del otro hotel: 404 en detalle, estado, edición, historial y fotos
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderB1, mock.UserAdminA, nil), http.StatusNotFound, nil)
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderB1+"/status", mock.UserAdminA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusNotFound, nil)
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderB1, mock.UserAdminA, domain.UpdateOrderRequest{Description: "x"}), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderB1+"/events", mock.UserAdminA, nil), http.StatusNotFound, nil)

	var filtered []domain.Order
	expect(t, app.do("GET", "/v1/orders?status=IN_PROGRESS", mock.UserTechA, nil), http.StatusOK, &filtered)
	if len(filtered) != 1 || filtered[0].ID != mock.OrderA2 {
		t.Fatalf("filtro por estado: %+v", filtered)
	}
	expect(t, app.do("GET", "/v1/orders?assignedTo=me", mock.UserTechA, nil), http.StatusOK, &filtered)
	if len(filtered) != 1 || filtered[0].ID != mock.OrderA2 {
		t.Fatalf("assignedTo=me: %+v", filtered)
	}
	expect(t, app.do("GET", "/v1/orders?location=piscina", mock.UserTechA, nil), http.StatusOK, &filtered)
	if len(filtered) != 1 || filtered[0].ID != mock.OrderA2 {
		t.Fatalf("filtro por sector: %+v", filtered)
	}
	expect(t, app.do("GET", "/v1/orders?status=CUALQUIERA", mock.UserTechA, nil), http.StatusBadRequest, nil)

	t.Run("paginado", func(t *testing.T) {
		rr := app.do("GET", "/v1/orders?limit=1", mock.UserAdminA, nil)
		var p1 []domain.Order
		expect(t, rr, http.StatusOK, &p1)
		cur := rr.Header().Get("X-Next-Cursor")
		var p2 []domain.Order
		expect(t, app.do("GET", "/v1/orders?limit=1&before="+cur, mock.UserAdminA, nil), http.StatusOK, &p2)
		if len(p1) != 1 || len(p2) != 1 || p1[0].ID == p2[0].ID || cur == "" {
			t.Fatalf("paginado: %v %v %q", p1, p2, cur)
		}
	})
}

func TestOrdersApplicantSeesOnlyOwn(t *testing.T) {
	app := newTestApp(t)
	// otra orden del hotel A creada por el técnico
	var created domain.CreateOrderResponse
	expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Cocina", Description: "Pierde la canilla"}), http.StatusCreated, &created)

	var mine []domain.Order
	expect(t, app.do("GET", "/v1/orders", mock.UserAppA, nil), http.StatusOK, &mine)
	for _, o := range mine {
		if o.ApplicantID == nil || *o.ApplicantID != mock.UserAppA {
			t.Fatalf("el solicitante ve una orden ajena: %+v", o)
		}
	}
	expect(t, app.do("GET", "/v1/orders/"+created.ID, mock.UserAppA, nil), http.StatusNotFound, nil)
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderA1, mock.UserAppA, nil), http.StatusOK, nil)
}

func TestOrdersCreate(t *testing.T) {
	app := newTestApp(t)

	var res domain.CreateOrderResponse
	expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{
		ApplicantName: "Ana López (Gobernanta)", Priority: "ALTA", Location: "Habitación - 302",
		FailureType: "Baño y Fontanería", Description: "Pérdida de agua en bacha",
	}), http.StatusCreated, &res)
	o := *res.Order
	if res.Number != 2590 || o.SectorID == nil || o.Sector != "Habitación" || o.PlaceDetail == nil || *o.PlaceDetail != "302" ||
		o.FailureTypeID == nil || o.ApplicantID == nil || *o.ApplicantID != mock.UserAppA || o.Status != domain.StatusPending ||
		o.Location != "Habitación - 302" || o.ApplicantName != "Ana López (Gobernanta)" {
		t.Fatalf("orden creada inesperada: %+v", o)
	}
	// numeración por hotel: el hotel B sigue su propia secuencia
	expect(t, app.do("POST", "/v1/orders", mock.UserAppB, domain.CreateOrderRequest{Location: "Cocina", Description: "x"}), http.StatusCreated, &res)
	if res.Number != 101 {
		t.Fatalf("número del hotel B: %d", res.Number)
	}

	t.Run("evento CREATED", func(t *testing.T) {
		var evs []domain.OrderEvent
		expect(t, app.do("GET", "/v1/orders/"+o.ID+"/events", mock.UserAppA, nil), http.StatusOK, &evs)
		if len(evs) != 1 || evs[0].Kind != domain.EventCreated || evs[0].ActorName != "Ana López" {
			t.Fatalf("eventos: %+v", evs)
		}
	})

	t.Run("sector que no está en el catálogo: se conserva el texto", func(t *testing.T) {
		var r domain.CreateOrderResponse
		expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Lavandería - Secadora 2", Description: "No calienta"}), http.StatusCreated, &r)
		if r.Order.SectorID != nil || r.Order.Location != "Lavandería - Secadora 2" {
			t.Fatalf("orden: %+v", r.Order)
		}
	})

	t.Run("con sectorId de otro hotel → 400", func(t *testing.T) {
		var sectorsB []domain.CatalogItem
		expect(t, app.do("GET", "/v1/sectors", mock.UserTechB, nil), http.StatusOK, &sectorsB)
		expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{SectorID: &sectorsB[0].ID, Description: "x"}), http.StatusBadRequest, nil)
	})

	cases := []struct {
		name string
		user string
		req  domain.CreateOrderRequest
		code int
	}{
		{"sin descripción", mock.UserAppA, domain.CreateOrderRequest{Location: "Cocina"}, http.StatusBadRequest},
		{"sin ubicación", mock.UserAppA, domain.CreateOrderRequest{Description: "x"}, http.StatusBadRequest},
		{"prioridad inválida", mock.UserAppA, domain.CreateOrderRequest{Location: "Cocina", Description: "x", Priority: "URGENTE"}, http.StatusBadRequest},
		{"solicitante no asigna técnico", mock.UserAppA, domain.CreateOrderRequest{Location: "Cocina", Description: "x", OperatorName: ptr("Carlos Gómez")}, http.StatusForbidden},
		{"técnico de otro hotel", mock.UserAdminA, domain.CreateOrderRequest{Location: "Cocina", Description: "x", OperatorName: ptr("Diego Silva")}, http.StatusBadRequest},
		{"técnico por id de otro hotel", mock.UserAdminA, domain.CreateOrderRequest{Location: "Cocina", Description: "x", AssignedToID: ptr(mock.UserTechB)}, http.StatusBadRequest},
		{"foto que no es imagen", mock.UserAppA, domain.CreateOrderRequest{Location: "Cocina", Description: "x", PhotoBase64: ptr(base64.StdEncoding.EncodeToString([]byte("hola")))}, http.StatusBadRequest},
		{"sin token", "", domain.CreateOrderRequest{Location: "Cocina", Description: "x"}, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, app.do("POST", "/v1/orders", c.user, c.req), c.code, nil)
		})
	}

	t.Run("estado inicial: staff sí, solicitante no", func(t *testing.T) {
		var r domain.CreateOrderResponse
		expect(t, app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Bar", Description: "x", Status: "REJECTED"}), http.StatusCreated, &r)
		if r.Order.Status != domain.StatusRejected {
			t.Fatalf("estado: %s", r.Order.Status)
		}
		expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{Location: "Bar", Description: "x", Status: "RESOLVED"}), http.StatusCreated, &r)
		if r.Order.Status != domain.StatusPending {
			t.Fatalf("un solicitante no elige estado: %s", r.Order.Status)
		}
	})

	t.Run("foto en base64 va a Storage", func(t *testing.T) {
		var r domain.CreateOrderResponse
		photo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
		expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{Location: "Bar", Description: "x", PhotoBase64: &photo}), http.StatusCreated, &r)
		if r.Order.PhotoBase64 != nil || len(r.Order.Photos) != 1 || !strings.HasPrefix(r.Order.Photos[0].URL, "https://storage.test/hotels/"+mock.HotelA+"/order/") {
			t.Fatalf("foto: %+v / %+v", r.Order.PhotoBase64, r.Order.Photos)
		}
		var got domain.Order
		expect(t, app.do("GET", "/v1/orders/"+r.ID, mock.UserAppA, nil), http.StatusOK, &got)
		if len(got.Photos) != 1 {
			t.Fatalf("el detalle no trae la foto: %+v", got.Photos)
		}
	})
}

func TestOrdersNumberConcurrent(t *testing.T) {
	app := newTestApp(t)
	const n = 30
	numbers := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var r domain.CreateOrderResponse
			rr := app.do("POST", "/v1/orders", mock.UserTechA, domain.CreateOrderRequest{Location: "Cocina", Description: "paralelo"})
			if rr.Code == http.StatusCreated {
				expect(t, rr, http.StatusCreated, &r)
				numbers <- r.Number
			}
		}()
	}
	wg.Wait()
	close(numbers)
	seen := map[int]bool{}
	for num := range numbers {
		if seen[num] {
			t.Fatalf("número repetido: %d", num)
		}
		seen[num] = true
	}
	if len(seen) != n {
		t.Fatalf("se crearon %d de %d", len(seen), n)
	}
}

func TestOrdersUpdateStatus(t *testing.T) {
	app := newTestApp(t)
	// el solicitante se suscribe para recibir el aviso de resuelta
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserAppA, domain.SubscribeNotificationRequest{Token: "tok-ana", UserID: "otro-id-ignorado"}), http.StatusOK, nil)
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserTechA, domain.SubscribeNotificationRequest{Token: "tok-carlos"}), http.StatusOK, nil)
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserAppB, domain.SubscribeNotificationRequest{Token: "tok-pedro"}), http.StatusOK, nil)

	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserAppA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusForbidden, nil)
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserTechA, domain.UpdateOrderStatusRequest{Status: "TERMINADA"}), http.StatusBadRequest, nil)

	var res struct{ Order domain.Order }
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserTechA,
		domain.UpdateOrderStatusRequest{Status: "IN_PROGRESS", OperatorName: "Carlos Gómez", Comment: "Voy para allá"}), http.StatusOK, &res)
	if res.Order.Status != domain.StatusInProgress || res.Order.AssignedToID == nil || *res.Order.AssignedToID != mock.UserTechA {
		t.Fatalf("orden: %+v", res.Order)
	}
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserTechA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusOK, &res)
	if res.Order.ResolvedAt == nil {
		t.Fatal("resolvedAt vacío")
	}

	var evs []domain.OrderEvent
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderA1+"/events", mock.UserTechA, nil), http.StatusOK, &evs)
	kinds := []string{}
	for _, e := range evs {
		kinds = append(kinds, string(e.Kind))
	}
	// del más nuevo al más viejo
	if strings.Join(kinds, ",") != "STATUS_CHANGED,COMMENT,ASSIGNED,STATUS_CHANGED" {
		t.Fatalf("eventos: %v", kinds)
	}
	if evs[0].FromStatus == nil || *evs[0].FromStatus != domain.StatusInProgress || *evs[0].ToStatus != domain.StatusResolved {
		t.Fatalf("evento de estado: %+v", evs[0])
	}

	// avisos: resuelta al solicitante; nunca a otro hotel. El técnico se la
	// tomó él mismo, así que no recibe «te asignaron».
	var assigned, resolved bool
	for _, m := range app.push.Messages() {
		for _, tk := range m.Tokens {
			if tk == "tok-pedro" {
				t.Fatalf("aviso a un usuario de otro hotel: %+v", m)
			}
		}
		switch m.Data["type"] {
		case "ORDER_ASSIGNED":
			assigned = true
		case "ORDER_RESOLVED":
			resolved = len(m.Tokens) == 1 && m.Tokens[0] == "tok-ana"
		}
	}
	if assigned || !resolved {
		t.Fatalf("avisos: %+v", app.push.Messages())
	}

	// mismo estado sin cambios: no agrega eventos
	expect(t, app.do("PATCH", "/v1/orders/"+mock.OrderA1+"/status", mock.UserTechA, domain.UpdateOrderStatusRequest{Status: "RESOLVED"}), http.StatusOK, nil)
	var evs2 []domain.OrderEvent
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderA1+"/events", mock.UserTechA, nil), http.StatusOK, &evs2)
	if len(evs2) != len(evs) {
		t.Fatal("un PATCH sin cambios no debería generar eventos")
	}
}

func TestOrdersNewOrderNotifiesOnlySameHotel(t *testing.T) {
	app := newTestApp(t)
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserTechA, domain.SubscribeNotificationRequest{Token: "tok-a"}), http.StatusOK, nil)
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserTechB, domain.SubscribeNotificationRequest{Token: "tok-b"}), http.StatusOK, nil)
	expect(t, app.do("POST", "/v1/orders", mock.UserAppA, domain.CreateOrderRequest{Location: "Cocina", Description: "x"}), http.StatusCreated, nil)
	msgs := app.push.Messages()
	if len(msgs) != 1 || len(msgs[0].Tokens) != 1 || msgs[0].Tokens[0] != "tok-a" {
		t.Fatalf("avisos: %+v", msgs)
	}
	expect(t, app.do("POST", "/v1/notifications/subscribe", mock.UserTechA, domain.SubscribeNotificationRequest{}), http.StatusBadRequest, nil)
}

func TestOrdersUpdate(t *testing.T) {
	app := newTestApp(t)

	var o domain.Order
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAppA, domain.UpdateOrderRequest{Description: "Ahora gotea más", Priority: "MEDIA"}), http.StatusOK, &o)
	if o.Description != "Ahora gotea más" || o.Priority != domain.PriorityMedium {
		t.Fatalf("orden: %+v", o)
	}
	// el solicitante no puede editar una orden ajena (404) ni asignar
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAppA, domain.UpdateOrderRequest{OperatorName: ptr("Carlos Gómez")}), http.StatusForbidden, nil)
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAppA, domain.UpdateOrderRequest{Status: "RESOLVED"}), http.StatusForbidden, nil)
	// cancelar su orden
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAppA, domain.UpdateOrderRequest{Status: "REJECTED"}), http.StatusOK, &o)
	if o.Status != domain.StatusRejected {
		t.Fatalf("estado: %s", o.Status)
	}
	// ya no está pendiente: el solicitante no la puede modificar
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA1, mock.UserAppA, domain.UpdateOrderRequest{Description: "otra"}), http.StatusForbidden, nil)

	// staff: cambia ubicación y saca la asignación
	expect(t, app.do("PUT", "/v1/orders/"+mock.OrderA2, mock.UserAdminA, domain.UpdateOrderRequest{Location: "Cocina - Cocina 1", OperatorName: ptr("")}), http.StatusOK, &o)
	if o.Sector != "Cocina" || o.AssignedToID != nil || o.OperatorName != nil {
		t.Fatalf("orden: %+v", o)
	}
	var evs []domain.OrderEvent
	expect(t, app.do("GET", "/v1/orders/"+mock.OrderA2+"/events", mock.UserAdminA, nil), http.StatusOK, &evs)
	if len(evs) != 2 || evs[1].Kind != domain.EventEdited || evs[0].Kind != domain.EventAssigned {
		t.Fatalf("eventos: %+v", evs)
	}
}

func TestOrdersPhotoUpload(t *testing.T) {
	app := newTestApp(t)
	upload := func(user, orderID string, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "foto.jpg")
		_, _ = fw.Write(data)
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/v1/orders/"+orderID+"/attachments", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+app.token(user))
		rr := httptest.NewRecorder()
		app.router.ServeHTTP(rr, req)
		return rr
	}
	var att domain.Attachment
	expect(t, upload(mock.UserAppA, mock.OrderA1, pngBytes), http.StatusCreated, &att)
	if att.ContentType != "image/png" || att.URL == "" {
		t.Fatalf("adjunto: %+v", att)
	}
	expect(t, upload(mock.UserAppA, mock.OrderA1, []byte("%PDF-1.4 no es foto")), http.StatusBadRequest, nil)
	expect(t, upload(mock.UserAppA, mock.OrderA1, append(append([]byte{}, pngBytes...), make([]byte, domain.MaxAttachmentBytes)...)), http.StatusRequestEntityTooLarge, nil)
	expect(t, upload(mock.UserAdminA, mock.OrderB1, pngBytes), http.StatusNotFound, nil)
	expect(t, upload(mock.UserAppB, mock.OrderA1, pngBytes), http.StatusNotFound, nil)
}
