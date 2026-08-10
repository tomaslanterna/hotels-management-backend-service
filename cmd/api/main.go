package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hotels-management-backend-service/internal/adapters/handlers"
	"hotels-management-backend-service/internal/adapters/repository/mock"
	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/core/ports"
	"hotels-management-backend-service/internal/core/services"
)

func main() {
	// 1. Inicialización de Repositorios (PostgreSQL o Mock Fallback)
	connStr := os.Getenv("DATABASE_URL")

	var userRepo ports.UserRepository
	var filterRepo ports.FilterRepository
	var orderRepo ports.OrderRepository
	var reportRepo ports.ReportRepository
	var notificationRepo ports.NotificationRepository

	if connStr == "" {
		log.Println("⚠️ Variable de entorno DATABASE_URL no configurada. Usando adaptadores Mock en memoria...")
		userRepo = mock.NewUserRepository()
		filterRepo = mock.NewFilterRepository()
		orderRepo = mock.NewOrderRepository()
		reportRepo = mock.NewReportRepository()
		notificationRepo = mock.NewNotificationRepository()
	} else {
		db, err := postgres.NewDBConnection(connStr)
		if err != nil {
			log.Printf("⚠️ No se pudo conectar a PostgreSQL (%v). Usando adaptadores Mock en memoria...", err)
			userRepo = mock.NewUserRepository()
			filterRepo = mock.NewFilterRepository()
			orderRepo = mock.NewOrderRepository()
			reportRepo = mock.NewReportRepository()
			notificationRepo = mock.NewNotificationRepository()
		} else {
			defer db.Close()

			if err := postgres.InitSchemaAndSeed(db); err != nil {
				log.Printf("⚠️ Error inicializando esquema en PostgreSQL: %v", err)
			}

			userRepo = postgres.NewUserRepository(db)
			filterRepo = postgres.NewFilterRepository(db)
			orderRepo = postgres.NewOrderRepository(db)
			reportRepo = postgres.NewReportRepository(db)
			notificationRepo = postgres.NewNotificationRepository(db)
			log.Println("⚡ Repositorios PostgreSQL activos y listos para servir peticiones.")
		}
	}

	// 2. Inicialización de Servicios (Lógica de Negocio / Casos de Uso)
	authService := services.NewAuthService(userRepo)
	filterService := services.NewFilterService(filterRepo)
	orderService := services.NewOrderService(orderRepo)
	reportService := services.NewReportService(reportRepo, orderRepo)
	notificationService := services.NewNotificationService(notificationRepo)

	// 3. Inicialización de Handlers HTTP (Adaptadores Primarios)
	authHandler := handlers.NewAuthHandler(authService)
	filterHandler := handlers.NewFilterHandler(filterService)
	orderHandler := handlers.NewOrderHandler(orderService)
	reportHandler := handlers.NewReportHandler(reportService)
	notificationHandler := handlers.NewNotificationHandler(notificationService)

	// 4. Configuración del Router con Chi
	router := handlers.NewRouter(handlers.RouterConfig{
		AuthHandler:         authHandler,
		FilterHandler:       filterHandler,
		OrderHandler:        orderHandler,
		ReportHandler:       reportHandler,
		NotificationHandler: notificationHandler,
	})

	// 5. Configuración y Arranque del Servidor HTTP
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Canal para escuchar señales de apagado gradual (Graceful Shutdown)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("🚀 Servidor SIGEMA Backend (PostgreSQL Neon) iniciado en el puerto %s...", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Error crítico al iniciar el servidor: %v", err)
		}
	}()

	<-stop
	log.Println("🛑 Apagando el servidor gradualmente...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("❌ Error al detener el servidor: %v", err)
	}

	log.Println("✅ Servidor detenido correctamente.")
}
