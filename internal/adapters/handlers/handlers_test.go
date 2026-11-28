package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hotels-management-backend-service/internal/adapters/handlers"
	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/services"
)

func setupTestRouter() http.Handler {
	userRepo := mock.NewUserRepository()
	filterRepo := mock.NewFilterRepository()
	orderRepo := mock.NewOrderRepository()
	reportRepo := mock.NewReportRepository()
	notificationRepo := mock.NewNotificationRepository()

	authService := services.NewAuthService(userRepo)
	filterService := services.NewFilterService(filterRepo)
	notificationService := services.NewNotificationService(notificationRepo)
	orderService := services.NewOrderService(orderRepo, notificationService)
	reportService := services.NewReportService(reportRepo, orderRepo)

	authHandler := handlers.NewAuthHandler(authService)
	filterHandler := handlers.NewFilterHandler(filterService)
	orderHandler := handlers.NewOrderHandler(orderService)
	reportHandler := handlers.NewReportHandler(reportService)
	notificationHandler := handlers.NewNotificationHandler(notificationService)

	return handlers.NewRouter(handlers.RouterConfig{
		AuthHandler:         authHandler,
		FilterHandler:       filterHandler,
		OrderHandler:        orderHandler,
		ReportHandler:       reportHandler,
		NotificationHandler: notificationHandler,
	})
}

func Test1_AuthLogin(t *testing.T) {
	router := setupTestRouter()

	body := domain.LoginRequest{
		Username: "admin",
		Password: "123",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/auth/login", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.LoginResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Token != "mock-jwt-token-usr-admin" || res.User.Username != "admin" {
		t.Errorf("Respuesta de login inesperada: %+v", res)
	}
}

func Test2_AuthMe(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/auth/me", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var user domain.User
	if err := json.Unmarshal(rr.Body.Bytes(), &user); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if user.ID != "usr-admin" {
		t.Errorf("ID de usuario inesperado: %s", user.ID)
	}
}

func Test3_UpdateProfile(t *testing.T) {
	router := setupTestRouter()

	body := domain.UpdateProfileRequest{
		Name:      "Roberto Gómez",
		AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Jasper",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("PUT", "/v1/profile", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.GenericResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" {
		t.Errorf("Respuesta de perfil inesperada: %+v", res)
	}
}

func Test4_GetFilters(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/filters", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.FiltersResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if len(res.StatusOptions) == 0 || len(res.PriorityOptions) == 0 {
		t.Errorf("Opciones de filtro vacías")
	}
}

func Test5_GetOrders(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/orders?status=PENDING", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var orders []domain.Order
	if err := json.Unmarshal(rr.Body.Bytes(), &orders); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if len(orders) == 0 {
		t.Errorf("No se retornaron órdenes")
	}
}

func Test6_GetOrderByID(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/orders/2588", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var order domain.Order
	if err := json.Unmarshal(rr.Body.Bytes(), &order); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if order.ID != "2588" {
		t.Errorf("ID de orden esperado '2588', obtenido '%s'", order.ID)
	}
}

func Test7_CreateOrder(t *testing.T) {
	router := setupTestRouter()

	body := domain.CreateOrderRequest{
		ApplicantName: "Juan Pérez (Gobernanta)",
		Priority:      "MEDIA",
		Location:      "Habitación - Hab. 102",
		FailureType:   "Aire Acondicionado y Clima",
		Description:   "Aire acondicionado no enfría.",
		Observations:  "Huésped ingresa a las 18:00 hs.",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/orders", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Esperado status 201 Created, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var res domain.CreateOrderResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" || res.ID == "" {
		t.Errorf("Respuesta de creación inesperada: %+v", res)
	}
}

func Test8_UpdateOrderStatus(t *testing.T) {
	router := setupTestRouter()

	body := domain.UpdateOrderStatusRequest{
		Status:       "IN_PROGRESS",
		OperatorName: "Carlos M. (Técnico)",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("PATCH", "/v1/orders/2588/status", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.GenericResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" {
		t.Errorf("Respuesta de actualización inesperada: %+v", res)
	}
}

func Test9_ReportSummary(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/reports/summary", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.ReportSummary
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.TotalIncidentsThisMonth != 89 {
		t.Errorf("Total de incidentes esperado 89, obtenido %d", res.TotalIncidentsThisMonth)
	}
}

func Test10_ReportRecurring(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/reports/recurring", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res []domain.RecurringIncident
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if len(res) == 0 {
		t.Errorf("Lista de incidentes recurrentes vacía")
	}
}

func Test11_ReportExport(t *testing.T) {
	router := setupTestRouter()

	body := domain.ExportReportRequest{
		DateRange:   "month",
		Location:    "ALL",
		FailureType: "ALL",
		Priority:    "ALL",
		Status:      "ALL",
		Format:      "pdf",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/reports/export", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var orders []domain.Order
	if err := json.Unmarshal(rr.Body.Bytes(), &orders); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if len(orders) == 0 {
		t.Errorf("Exportación vacía")
	}
}

func Test12_NotificationSubscribe(t *testing.T) {
	router := setupTestRouter()

	body := domain.SubscribeNotificationRequest{
		Endpoint: "https://fcm.googleapis.com/fcm/send/test-token",
		Keys: domain.NotificationKeys{
			P256dh: "key-p256",
			Auth:   "key-auth",
		},
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/notifications/subscribe", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.GenericResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" {
		t.Errorf("Respuesta de suscripción inesperada: %+v", res)
	}
}

func Test13_CreateUser(t *testing.T) {
	router := setupTestRouter()

	body := domain.CreateUserRequest{
		Username: "nuevo_tecnico",
		Password: "123",
		Name:     "Pedro Ramírez",
		Role:     "TECHNICIAN",
		Cargo:    "Técnico de Climatización",
		Area:     "Mantenimiento & Clima",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/users", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Esperado status 201 Created, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var res domain.CreateUserResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" || res.User.Username != "nuevo_tecnico" {
		t.Errorf("Respuesta de creación de usuario inesperada: %+v", res)
	}
}

func Test14_UpdateUser(t *testing.T) {
	router := setupTestRouter()

	body := domain.CreateUserRequest{
		Name:      "Carlos Gómez Editado",
		RoleTitle: "Super Técnico",
		Cargo:     "Jefe Técnico",
		Area:      "Mantenimiento Central",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("PUT", "/v1/auth/users/usr-tecnico", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200 OK, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var user domain.User
	if err := json.Unmarshal(rr.Body.Bytes(), &user); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if user.Name != "Carlos Gómez Editado" || user.RoleTitle != "Super Técnico" {
		t.Errorf("Usuario no actualizado correctamente: %+v", user)
	}
}

func Test15_DeleteUser(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("DELETE", "/v1/auth/users/usr-colaborador", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200 OK, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var res domain.GenericResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if res.Status != "success" {
		t.Errorf("Respuesta de eliminación inesperada: %+v", res)
	}
}

func Test16_CreateOrderWithCustomStatus(t *testing.T) {
	router := setupTestRouter()

	body := domain.CreateOrderRequest{
		ApplicantName: "Marta Gómez",
		Priority:      "ALTA",
		Location:      "Generador",
		FailureType:   "General / Estructural",
		Description:   "Ruido en generador principal",
		Status:        "REJECTED",
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("POST", "/v1/orders", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Esperado status 201 Created, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var res domain.CreateOrderResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	// Verificar la orden por ID
	reqGet, _ := http.NewRequest("GET", "/v1/orders/"+res.ID, nil)
	rrGet := httptest.NewRecorder()
	router.ServeHTTP(rrGet, reqGet)

	var createdOrder domain.Order
	_ = json.Unmarshal(rrGet.Body.Bytes(), &createdOrder)

	if createdOrder.Status != "REJECTED" {
		t.Errorf("Estado de orden esperado 'REJECTED', obtenido '%s'", createdOrder.Status)
	}
}

func Test17_UpdateOrder(t *testing.T) {
	router := setupTestRouter()

	opName := "Juan Operador"
	body := domain.UpdateOrderRequest{
		ApplicantName: "Nuevo Solicitante",
		Priority:      "BAJA",
		Location:      "Azotea",
		FailureType:   "General / Estructural",
		Description:   "Descripción actualizada de la prueba",
		Observations:  "Observación actualizada",
		Status:        "RESOLVED",
		OperatorName:  &opName,
	}
	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest("PUT", "/v1/orders/2588", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200 OK, obtenido %d. Cuerpo: %s", rr.Code, rr.Body.String())
	}

	var updatedOrder domain.Order
	if err := json.Unmarshal(rr.Body.Bytes(), &updatedOrder); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	if updatedOrder.Status != "RESOLVED" || updatedOrder.Location != "Azotea" || updatedOrder.ApplicantName != "Nuevo Solicitante" {
		t.Errorf("Orden no actualizada correctamente: %+v", updatedOrder)
	}
}

func Test18_GetFiltersWithRejectedAndNewLocations(t *testing.T) {
	router := setupTestRouter()

	req, _ := http.NewRequest("GET", "/v1/filters", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, obtenido %d", rr.Code)
	}

	var res domain.FiltersResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("Error deserializando respuesta: %v", err)
	}

	hasRejected := false
	for _, opt := range res.StatusOptions {
		if opt.Value == "REJECTED" && opt.Label == "Rechazada" {
			hasRejected = true
			break
		}
	}

	if !hasRejected {
		t.Errorf("No se encontró el estado REJECTED en StatusOptions")
	}

	expectedLocations := map[string]bool{
		"Generador":        false,
		"Azotea":           false,
		"Sala de calderas": false,
		"Sala de bombas":   false,
	}

	for _, opt := range res.LocationOptions {
		if _, ok := expectedLocations[opt.Value]; ok {
			expectedLocations[opt.Value] = true
		}
	}

	for loc, found := range expectedLocations {
		if !found {
			t.Errorf("Ubicación esperada '%s' no encontrada en LocationOptions", loc)
		}
	}
}

func Test14_OrderCreationAndResolutionNotifications(t *testing.T) {
	router := setupTestRouter()

	// 1. Suscribir técnico
	techSub := domain.SubscribeNotificationRequest{
		Token:      "fcm-token-carlos-gomez",
		UserID:     "usr-tecnico",
		UserName:   "Carlos Gómez",
		UserRole:   "TECHNICIAN",
		UserGroup:  "TECHNICIAN",
		DeviceType: "android",
	}
	techBody, _ := json.Marshal(techSub)
	req1, _ := http.NewRequest("POST", "/v1/notifications/subscribe", bytes.NewBuffer(techBody))
	req1.Header.Set("Content-Type", "application/json")
	rr1 := httptest.NewRecorder()
	router.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusOK {
		t.Fatalf("Error al suscribir técnico, status: %d", rr1.Code)
	}

	// 2. Suscribir solicitante
	appSub := domain.SubscribeNotificationRequest{
		Token:      "fcm-token-ana-lopez",
		UserID:     "usr-colaborador",
		UserName:   "Ana López",
		UserRole:   "APPLICANT",
		UserGroup:  "APPLICANT",
		DeviceType: "android",
	}
	appBody, _ := json.Marshal(appSub)
	req2, _ := http.NewRequest("POST", "/v1/notifications/subscribe", bytes.NewBuffer(appBody))
	req2.Header.Set("Content-Type", "application/json")
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("Error al suscribir solicitante, status: %d", rr2.Code)
	}

	// 3. Crear orden asignada al técnico Carlos Gómez
	opName := "Carlos Gómez"
	orderReq := domain.CreateOrderRequest{
		ApplicantName: "Ana López",
		Priority:      "HIGH",
		Location:      "Habitación 302",
		FailureType:   "Sanitario",
		Description:   "Pérdida de agua en bacha",
		OperatorName:  &opName,
	}
	orderBody, _ := json.Marshal(orderReq)
	req3, _ := http.NewRequest("POST", "/v1/orders", bytes.NewBuffer(orderBody))
	req3.Header.Set("Content-Type", "application/json")
	rr3 := httptest.NewRecorder()
	router.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusCreated {
		t.Fatalf("Esperado status 201 en creación de orden, obtenido %d", rr3.Code)
	}

	var created domain.CreateOrderResponse
	_ = json.Unmarshal(rr3.Body.Bytes(), &created)
	if created.ID == "" {
		t.Fatalf("ID de orden vacía")
	}

	// 4. Actualizar estado a RESOLVED
	updateReq := domain.UpdateOrderStatusRequest{
		Status:       "RESOLVED",
		OperatorName: "Carlos Gómez",
	}
	updateBody, _ := json.Marshal(updateReq)
	req4, _ := http.NewRequest("PATCH", "/v1/orders/"+created.ID+"/status", bytes.NewBuffer(updateBody))
	req4.Header.Set("Content-Type", "application/json")
	rr4 := httptest.NewRecorder()
	router.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusOK {
		t.Fatalf("Esperado status 200 en actualización a RESOLVED, obtenido %d", rr4.Code)
	}
}


