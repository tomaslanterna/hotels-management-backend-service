package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"hotels-management-backend-service/internal/adapters/handlers"
	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/adapters/security"
	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/services"
)

const (
	testPassword = "secret-123"
	testSecret   = "test-secret-de-al-menos-32-caracteres!!"
)

var (
	hashOnce sync.Once
	testHash string
)

func passwordHash() string {
	hashOnce.Do(func() {
		b, _ := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
		testHash = string(b)
	})
	return testHash
}

// testApp es la API completa con los repositorios en memoria.
type testApp struct {
	t      *testing.T
	router http.Handler
	store  *mock.Store
	tokens *security.JWTService
	clock  *testClock
	tokMu  sync.Mutex
	tok    map[string]string
	push   *mock.PushSender
	files  *mock.FileStorage
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	store := mock.NewStore(passwordHash())
	clock := &testClock{t: time.Now()}
	tokens, err := security.NewJWTService(testSecret, 12*time.Hour, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	hasher := security.NewBcryptHasher(bcrypt.MinCost)

	userRepo := mock.NewUserRepository(store)
	hotelRepo := mock.NewHotelRepository(store)
	authService := services.NewAuthService(userRepo, hotelRepo, hasher, tokens)
	userService := services.NewUserService(userRepo, hasher)
	push := &mock.PushSender{}
	files := mock.NewFileStorage()
	catalogRepo := mock.NewCatalogRepository(store)
	notificationService := services.NewNotificationService(mock.NewNotificationRepository(store), userRepo, push)
	orderRepo := mock.NewOrderRepository(store)
	orderService := services.NewOrderService(services.OrderDeps{
		Orders: orderRepo, Catalogs: catalogRepo, Users: userRepo, Attachments: mock.NewAttachmentRepository(store),
		Storage: files, Notifier: notificationService, Clock: clock.Now, SyncNotifications: true,
	})

	kenfixService := services.NewKenfixService(services.KenfixDeps{
		Kenfix: mock.NewKenfixRepository(store), Hotels: hotelRepo, Attachments: mock.NewAttachmentRepository(store),
		Storage: files, Notifier: notificationService, Clock: clock.Now,
	})

	router := handlers.NewRouter(handlers.RouterConfig{
		AuthService:    authService,
		AuthHandler:    handlers.NewAuthHandler(authService, userService),
		HotelHandler:   handlers.NewHotelHandler(services.NewHotelService(hotelRepo)),
		CatalogHandler: handlers.NewCatalogHandler(services.NewCatalogService(catalogRepo)),
		OrderHandler:   handlers.NewOrderHandler(orderService),
		ReportHandler: handlers.NewReportHandler(services.NewReportService(services.ReportDeps{
			Reports: mock.NewReportRepository(store), Orders: orderRepo, Hotels: hotelRepo,
			Controls: mock.NewControlRepository(store), Consumption: mock.NewConsumptionRepository(store), Clock: clock.Now,
		})),
		NotificationHandler: handlers.NewNotificationHandler(notificationService),
		ControlHandler: handlers.NewControlHandler(services.NewControlService(services.ControlDeps{
			Controls: mock.NewControlRepository(store), Equipment: mock.NewEquipmentRepository(store),
			Catalogs: catalogRepo, Hotels: hotelRepo, Attachments: mock.NewAttachmentRepository(store),
			Storage: files, Clock: clock.Now,
		})),
		ConsumptionHandler: handlers.NewConsumptionHandler(services.NewConsumptionService(
			mock.NewConsumptionRepository(store), hotelRepo, clock.Now)),
		LogbookHandler: handlers.NewLogbookHandler(services.NewLogbookService(services.LogbookDeps{
			Entries: mock.NewLogbookRepository(store), Catalogs: catalogRepo, Hotels: hotelRepo,
			Attachments: mock.NewAttachmentRepository(store), Storage: files, Clock: clock.Now,
		})),
		HomeHandler: handlers.NewHomeHandler(services.NewHomeService(services.HomeDeps{
			Hotels: hotelRepo, Controls: mock.NewControlRepository(store), Consumption: mock.NewConsumptionRepository(store),
			Orders: orderRepo, Logbook: mock.NewLogbookRepository(store), Kenfix: kenfixService, Clock: clock.Now,
		})),
		KenfixHandler: handlers.NewKenfixHandler(kenfixService),
	})
	return &testApp{t: t, router: router, store: store, tokens: tokens, clock: clock, tok: map[string]string{}, push: push, files: files}
}

// setClock mueve el reloj y descarta los tokens emitidos con la hora anterior.
func (a *testApp) setClock(t time.Time) {
	a.clock.mu.Lock()
	a.clock.t = t
	a.clock.mu.Unlock()
	a.tokMu.Lock()
	a.tok = map[string]string{}
	a.tokMu.Unlock()
}

// token devuelve un token válido del usuario (firmado como lo haría el login).
func (a *testApp) token(userID string) string {
	a.tokMu.Lock()
	defer a.tokMu.Unlock()
	if tk, ok := a.tok[userID]; ok {
		return tk
	}
	u, err := mock.NewUserRepository(a.store).GetByID(context.Background(), userID)
	if err != nil {
		a.t.Fatalf("usuario de prueba %s: %v", userID, err)
	}
	c := domain.TokenClaims{UserID: u.ID, Role: u.Role, MustChangePassword: u.MustChangePassword}
	if u.HotelID != nil {
		c.HotelID = *u.HotelID
	}
	tk, _, err := a.tokens.Issue(c)
	if err != nil {
		a.t.Fatal(err)
	}
	a.tok[userID] = tk
	return tk
}

type reqOpt func(*http.Request)

func withHeader(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

// do hace un request como el usuario (userID vacío = sin token).
func (a *testApp) do(method, path, userID string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if s, ok := body.(string); ok {
			buf.WriteString(s)
		} else if err := json.NewEncoder(&buf).Encode(body); err != nil {
			a.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		req.Header.Set("Authorization", "Bearer "+a.token(userID))
	}
	for _, o := range opts {
		o(req)
	}
	rr := httptest.NewRecorder()
	a.router.ServeHTTP(rr, req)
	return rr
}

// expect verifica el código y decodifica el cuerpo en out (si no es nil).
func expect(t *testing.T, rr *httptest.ResponseRecorder, code int, out any) {
	t.Helper()
	if rr.Code != code {
		t.Fatalf("esperado %d, obtenido %d: %s", code, rr.Code, rr.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
			t.Fatalf("respuesta inválida: %v: %s", err, rr.Body.String())
		}
	}
}

func errorCode(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var e handlers.ErrorResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &e)
	return e.Code
}

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}
