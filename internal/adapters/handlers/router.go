package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

type RouterConfig struct {
	AuthHandler         *AuthHandler
	FilterHandler       *FilterHandler
	OrderHandler        *OrderHandler
	ReportHandler       *ReportHandler
	NotificationHandler *NotificationHandler
}

func NewRouter(cfg RouterConfig) http.Handler {
	r := chi.NewRouter()

	// Middlewares
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Configuración de CORS universal (Next.js, Vercel, Capacitor, Mobile)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"https://hotels-management-web-app.vercel.app",
			"https://*.vercel.app",
			"capacitor://localhost",
			"http://localhost",
			"https://*",
			"http://*",
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Health Check
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		respondWithJSON(w, http.StatusOK, map[string]string{"status": "OK"})
	})

	// Rutas v1
	r.Route("/v1", func(r chi.Router) {
		// 1. Autenticación, Perfil y Gestión de Usuarios
		r.Post("/auth/login", cfg.AuthHandler.Login)
		r.Get("/auth/me", cfg.AuthHandler.GetMe)
		r.Put("/profile", cfg.AuthHandler.UpdateProfile)
		r.Post("/users", cfg.AuthHandler.CreateUser)
		r.Get("/users", cfg.AuthHandler.GetUsers)
		r.Put("/auth/users/{id}", cfg.AuthHandler.UpdateUser)
		r.Delete("/auth/users/{id}", cfg.AuthHandler.DeleteUser)
		r.Put("/users/{id}", cfg.AuthHandler.UpdateUser)
		r.Delete("/users/{id}", cfg.AuthHandler.DeleteUser)

		// 2. Filtros Dinámicos
		r.Get("/filters", cfg.FilterHandler.GetFilters)

		// 3. Órdenes de Servicio e Incidencias
		r.Get("/orders", cfg.OrderHandler.GetOrders)
		r.Get("/orders/{id}", cfg.OrderHandler.GetOrderByID)
		r.Post("/orders", cfg.OrderHandler.CreateOrder)
		r.Put("/orders/{id}", cfg.OrderHandler.UpdateOrder)
		r.Patch("/orders/{id}/status", cfg.OrderHandler.UpdateOrderStatus)

		// 4. Reportes y Analíticas
		r.Get("/reports/summary", cfg.ReportHandler.GetSummary)
		r.Get("/reports/recurring", cfg.ReportHandler.GetRecurring)
		r.Get("/reports/sectors", cfg.ReportHandler.GetSectors)
		r.Post("/reports/export", cfg.ReportHandler.ExportReport)

		// 5. Notificaciones Push
		r.Post("/notifications/subscribe", cfg.NotificationHandler.Subscribe)
	})

	return r
}
