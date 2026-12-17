package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	fbadapter "hotels-management-backend-service/internal/adapters/firebase"
	"hotels-management-backend-service/internal/adapters/handlers"
	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/adapters/s3storage"
	"hotels-management-backend-service/internal/adapters/security"
	"hotels-management-backend-service/internal/core/ports"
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
	attachmentRepo := postgres.NewAttachmentRepository(db)
	hasher := security.NewBcryptHasher(0)

	// Firebase: avisos push (FCM) y fotos (Storage). Sin credenciales, los avisos
	// quedan en el log. Las fotos van a S3 si hay PHOTOS_S3_BUCKET; si no, a
	// Firebase Storage; sin ninguno de los dos, en modo compatibilidad.
	s3Bucket := os.Getenv("PHOTOS_S3_BUCKET")
	var pushSender ports.PushSender
	var fileStorage ports.FileStorage
	fbApp, err := fbadapter.NewApp(context.Background(), fbadapter.Config{
		CredentialsJSON: os.Getenv("FIREBASE_CREDENTIALS_JSON"),
		CredentialsFile: firebaseCredentialsFile(),
		StorageBucket:   os.Getenv("FIREBASE_STORAGE_BUCKET"),
	})
	if err != nil {
		return err
	}
	if fbApp == nil {
		slog.Warn("Firebase sin credenciales: push en modo simulación")
	} else {
		if sender, err := fbadapter.NewPushSender(context.Background(), fbApp); err != nil {
			slog.Error("FCM no disponible", "err", err)
		} else {
			pushSender = sender
		}
		if bucket := os.Getenv("FIREBASE_STORAGE_BUCKET"); bucket != "" && s3Bucket == "" {
			st, err := fbadapter.NewStorage(context.Background(), fbApp, bucket)
			if err != nil {
				return err
			}
			fileStorage = st
		}
	}
	if s3Bucket != "" {
		region := cmp.Or(os.Getenv("PHOTOS_S3_REGION"), os.Getenv("AWS_REGION"))
		st, err := s3storage.NewFromEnv(context.Background(), s3Bucket, region)
		if err != nil {
			return err
		}
		fileStorage = st
		slog.Info("fotos en S3", "bucket", s3Bucket, "region", region)
	}
	if fileStorage == nil {
		slog.Warn("sin almacenamiento de fotos: las fotos nuevas se guardan en modo compatibilidad")
	}

	// 4. Servicios (casos de uso)
	authService := services.NewAuthService(userRepo, hotelRepo, hasher, tokens)
	userService := services.NewUserService(userRepo, hasher)
	hotelService := services.NewHotelService(hotelRepo)
	catalogService := services.NewCatalogService(catalogRepo)
	notificationService := services.NewNotificationService(notificationRepo, userRepo, pushSender)
	orderService := services.NewOrderService(services.OrderDeps{
		Orders: orderRepo, Catalogs: catalogRepo, Users: userRepo, Attachments: attachmentRepo,
		Storage: fileStorage, Notifier: notificationService,
	})
	controlRepo := postgres.NewControlRepository(db)
	consumptionRepo := postgres.NewConsumptionRepository(db)
	reportService := services.NewReportService(services.ReportDeps{
		Reports: reportRepo, Orders: orderRepo, Hotels: hotelRepo, Controls: controlRepo, Consumption: consumptionRepo,
	})
	logbookRepo := postgres.NewLogbookRepository(db)
	controlService := services.NewControlService(services.ControlDeps{
		Controls: controlRepo, Equipment: postgres.NewEquipmentRepository(db),
		Catalogs: catalogRepo, Hotels: hotelRepo, Attachments: attachmentRepo, Storage: fileStorage,
	})

	kenfixService := services.NewKenfixService(services.KenfixDeps{
		Kenfix: postgres.NewKenfixRepository(db), Hotels: hotelRepo, Attachments: attachmentRepo,
		Storage: fileStorage, Notifier: notificationService,
	})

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
		ControlHandler:      handlers.NewControlHandler(controlService),
		ConsumptionHandler: handlers.NewConsumptionHandler(services.NewConsumptionService(
			consumptionRepo, hotelRepo, nil)),
		LogbookHandler: handlers.NewLogbookHandler(services.NewLogbookService(services.LogbookDeps{
			Entries: logbookRepo, Catalogs: catalogRepo, Hotels: hotelRepo,
			Attachments: attachmentRepo, Storage: fileStorage,
		})),
		KenfixHandler: handlers.NewKenfixHandler(kenfixService),
		HomeHandler: handlers.NewHomeHandler(services.NewHomeService(services.HomeDeps{
			Hotels: hotelRepo, Controls: controlRepo, Consumption: consumptionRepo, Orders: orderRepo, Logbook: logbookRepo,
			Kenfix: kenfixService,
		})),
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

// firebaseCredentialsFile: FIREBASE_CREDENTIALS_FILE o, en desarrollo, el JSON de
// la cuenta de servicio en la carpeta actual (está en .gitignore).
func firebaseCredentialsFile() string {
	if f := os.Getenv("FIREBASE_CREDENTIALS_FILE"); f != "" {
		return f
	}
	if matches, _ := filepath.Glob("*firebase-adminsdk*.json"); len(matches) > 0 {
		return matches[0]
	}
	return ""
}
