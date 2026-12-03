package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"hotels-management-backend-service/internal/adapters/handlers"
	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/adapters/security"
	"hotels-management-backend-service/internal/core/services"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("el servidor terminó con error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// 1. Configuración
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		return errors.New("falta la variable DATABASE_URL")
	}
	tokens, err := security.NewJWTService(os.Getenv("JWT_SECRET"), envDuration("JWT_TTL", 12*time.Hour), nil)
	if err != nil {
		return err
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// 2. Base de datos (el esquema se migra aparte con cmd/migrate)
	db, err := postgres.NewDBConnection(connStr)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := postgres.CheckSchema(context.Background(), db); err != nil {
		return err
	}

	// 3. Repositorios (adaptadores secundarios)
	userRepo := postgres.NewUserRepository(db)
	hotelRepo := postgres.NewHotelRepository(db)
	catalogRepo := postgres.NewCatalogRepository(db)
	orderRepo := postgres.NewOrderRepository(db)
	reportRepo := postgres.NewReportRepository(db)
	notificationRepo := postgres.NewNotificationRepository(db)
	hasher := security.NewBcryptHasher(0)

	// 4. Servicios (casos de uso)
	authService := services.NewAuthService(userRepo, hotelRepo, hasher, tokens)
	userService := services.NewUserService(userRepo, hasher)
	hotelService := services.NewHotelService(hotelRepo)
	catalogService := services.NewCatalogService(catalogRepo)
	notificationService := services.NewNotificationService(notificationRepo)
	orderService := services.NewOrderService(orderRepo, notificationService)
	reportService := services.NewReportService(reportRepo, orderRepo)

	// 5. HTTP
	router := handlers.NewRouter(handlers.RouterConfig{
		AuthService:         authService,
		AllowedOrigins:      envList("CORS_ALLOWED_ORIGINS"),
		AuthHandler:         handlers.NewAuthHandler(authService, userService),
		HotelHandler:        handlers.NewHotelHandler(hotelService),
		CatalogHandler:      handlers.NewCatalogHandler(catalogService),
		OrderHandler:        handlers.NewOrderHandler(orderService),
		ReportHandler:       handlers.NewReportHandler(reportService),
		NotificationHandler: handlers.NewNotificationHandler(notificationService),
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("servidor SIGEMA iniciado", "port", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info("apagando el servidor")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func envList(name string) []string {
	var out []string
	for _, s := range strings.Split(os.Getenv(name), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func envDuration(name string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(name)); err == nil && d > 0 {
		return d
	}
	return def
}
