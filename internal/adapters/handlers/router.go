package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"hotels-management-backend-service/internal/core/ports"
)

type RouterConfig struct {
	AuthService         ports.AuthService
	AllowedOrigins      []string
	AuthHandler         *AuthHandler
	HotelHandler        *HotelHandler
	CatalogHandler      *CatalogHandler
	OrderHandler        *OrderHandler
	ReportHandler       *ReportHandler
	NotificationHandler *NotificationHandler
	ControlHandler      *ControlHandler
	ConsumptionHandler  *ConsumptionHandler
	LogbookHandler      *LogbookHandler
	KenfixHandler       *KenfixHandler
	HomeHandler         *HomeHandler
}

// DefaultAllowedOrigins se usa si CORS_ALLOWED_ORIGINS está vacía: el front en
// desarrollo, el front en Vercel y la app Capacitor (iOS usa capacitor://localhost;
// Android, http o https://localhost según la versión). No se aceptan comodines
// como https://* ni https://*.vercel.app: cualquiera puede publicar en Vercel.
var DefaultAllowedOrigins = []string{
	"http://localhost:3000",
	"http://127.0.0.1:3000",
	"https://hotels-management-web-app.vercel.app",
	"capacitor://localhost",
	"http://localhost",
	"https://localhost",
}

func NewRouter(cfg RouterConfig) http.Handler {
	r := chi.NewRouter()

	r.Use(RequestLogger)
	r.Use(middleware.Recoverer)

	origins := cfg.AllowedOrigins
	if len(origins) == 0 {
		origins = DefaultAllowedOrigins
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Hotel-Id", "X-Request-Id"},
		ExposedHeaders: []string{"X-Next-Cursor", "X-Request-Id"},
		MaxAge:         300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		respondWithJSON(w, http.StatusOK, map[string]string{"status": "OK"})
	})

	r.Route("/v1", func(r chi.Router) {
		r.Post("/auth/login", cfg.AuthHandler.Login)

		// Todo lo demás requiere token. El hotel sale del token (o de X-Hotel-Id
		// para un SUPERADMIN); nunca del body ni de la query.
		r.Group(func(r chi.Router) {
			r.Use(Authenticate(cfg.AuthService))

			// Autenticación y perfil
			r.Get("/auth/me", cfg.AuthHandler.GetMe)
			r.Post("/auth/change-password", cfg.AuthHandler.ChangePassword)
			r.Put("/profile", cfg.AuthHandler.UpdateProfile)

			// Inicio
			r.Get("/home/today", cfg.HomeHandler.Today)

			// Hoteles (SUPERADMIN)
			r.Get("/hotels", cfg.HotelHandler.List)
			r.Post("/hotels", cfg.HotelHandler.Create)
			r.Patch("/hotels/{id}", cfg.HotelHandler.Update)

			// Usuarios del hotel (ADMIN). /auth/users/* queda como alias de la versión anterior.
			r.Get("/users", cfg.AuthHandler.GetUsers)
			r.Post("/users", cfg.AuthHandler.CreateUser)
			r.Put("/users/{id}", cfg.AuthHandler.UpdateUser)
			r.Delete("/users/{id}", cfg.AuthHandler.DeleteUser)
			r.Post("/auth/users", cfg.AuthHandler.CreateUser)
			r.Put("/auth/users/{id}", cfg.AuthHandler.UpdateUser)
			r.Delete("/auth/users/{id}", cfg.AuthHandler.DeleteUser)
			r.Get("/technicians", cfg.AuthHandler.GetTechnicians)

			// Catálogos
			r.Get("/filters", cfg.CatalogHandler.GetFilters)
			r.Get("/sectors", cfg.CatalogHandler.ListSectors())
			r.Post("/sectors", cfg.CatalogHandler.CreateSector())
			r.Patch("/sectors/{id}", cfg.CatalogHandler.UpdateSector())
			r.Get("/failure-types", cfg.CatalogHandler.ListFailureTypes())
			r.Post("/failure-types", cfg.CatalogHandler.CreateFailureType())
			r.Patch("/failure-types/{id}", cfg.CatalogHandler.UpdateFailureType())

			// Órdenes de servicio
			r.Get("/orders", cfg.OrderHandler.GetOrders)
			r.Get("/orders/{id}", cfg.OrderHandler.GetOrderByID)
			r.Post("/orders", cfg.OrderHandler.CreateOrder)
			r.Put("/orders/{id}", cfg.OrderHandler.UpdateOrder)
			r.Patch("/orders/{id}/status", cfg.OrderHandler.UpdateOrderStatus)
			r.Get("/orders/{id}/events", cfg.OrderHandler.GetOrderEvents)
			r.Post("/orders/{id}/attachments", cfg.OrderHandler.UploadPhoto)

			// Controles (check list diario, rutina SAC + piscina), estándares y equipos
			r.Get("/control-templates", cfg.ControlHandler.ListTemplates)
			r.Patch("/control-template-items/{id}", cfg.ControlHandler.UpdateItem)
			r.Get("/standards", cfg.ControlHandler.ListStandards)
			r.Get("/control-runs", cfg.ControlHandler.ListRuns)
			r.Get("/control-runs/latest", cfg.ControlHandler.LatestRun)
			r.Get("/control-runs/{id}", cfg.ControlHandler.GetRun)
			r.Post("/control-runs", cfg.ControlHandler.CreateRun)
			r.Post("/control-runs/{id}/attachments", cfg.ControlHandler.UploadRunPhoto)
			r.Get("/equipment", cfg.ControlHandler.ListEquipment)
			r.Post("/equipment", cfg.ControlHandler.CreateEquipment)
			r.Patch("/equipment/{id}", cfg.ControlHandler.UpdateEquipment)

			// Consumos (gas y agua)
			r.Get("/meters", cfg.ConsumptionHandler.ListMeters)
			r.Get("/consumption-readings", cfg.ConsumptionHandler.List)
			r.Get("/consumption-readings/latest", cfg.ConsumptionHandler.Latest)
			r.Get("/consumption-readings/{id}", cfg.ConsumptionHandler.Get)
			r.Post("/consumption-readings", cfg.ConsumptionHandler.Create)

			// Libro de novedades
			r.Get("/logbook", cfg.LogbookHandler.List)
			r.Get("/logbook/{id}", cfg.LogbookHandler.Get)
			r.Post("/logbook", cfg.LogbookHandler.Create)
			r.Patch("/logbook/{id}/resolve", cfg.LogbookHandler.Resolve)
			r.Post("/logbook/{id}/attachments", cfg.LogbookHandler.UploadPhoto)

			// Ken-Fix (revisión preventiva de habitaciones)
			if cfg.KenfixHandler != nil {
				r.Route("/kenfix", cfg.KenfixHandler.Routes)
			}

			// Reportes
			r.Get("/reports/summary", cfg.ReportHandler.GetSummary)
			r.Get("/reports/recurring", cfg.ReportHandler.GetRecurring)
			r.Get("/reports/sectors", cfg.ReportHandler.GetSectors)
			r.Get("/reports/kpis", cfg.ReportHandler.GetKPIs)
			r.Post("/reports/export", cfg.ReportHandler.ExportReport)

			// Notificaciones push
			r.Post("/notifications/subscribe", cfg.NotificationHandler.Subscribe)
			r.Get("/notifications", cfg.NotificationHandler.Inbox)
			r.Post("/notifications/read", cfg.NotificationHandler.MarkRead)
		})
	})

	return r
}
