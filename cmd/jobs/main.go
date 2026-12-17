// Tareas programadas de SIGEMA.
//
//	go run ./cmd/jobs kenfix-daily
//
// kenfix-daily manda, una vez por día y por hotel, el aviso "se bloquean hoy"
// de Ken-Fix a ADMIN y TECHNICIAN. Solo sale entre las 7:00 y la hora de
// liberación del hotel (12:00 por defecto), así que se puede correr cada 15
// minutos: la primera corrida dentro de la ventana lo manda y las demás no
// hacen nada. Ver docs/kenfix.md para el timer de systemd.
//
// Variables: DATABASE_URL (requerida) y las de Firebase del API
// (FIREBASE_CREDENTIALS_JSON o FIREBASE_CREDENTIALS_FILE). Sin Firebase el
// aviso queda igual en la campanita de la app.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	fbadapter "hotels-management-backend-service/internal/adapters/firebase"
	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/core/ports"
	"hotels-management-backend-service/internal/core/services"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if len(os.Args) < 2 || os.Args[1] != "kenfix-daily" {
		slog.Error("uso: jobs kenfix-daily")
		os.Exit(2)
	}
	if err := kenfixDaily(); err != nil {
		slog.Error("la tarea terminó con error", "err", err)
		os.Exit(1)
	}
}

func kenfixDaily() error {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		return errors.New("falta la variable DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	db, err := postgres.NewDBConnection(connStr)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := postgres.CheckSchema(ctx, db); err != nil {
		return err
	}

	var push ports.PushSender
	fbApp, err := fbadapter.NewApp(ctx, fbadapter.Config{
		CredentialsJSON: os.Getenv("FIREBASE_CREDENTIALS_JSON"),
		CredentialsFile: os.Getenv("FIREBASE_CREDENTIALS_FILE"),
	})
	if err != nil {
		return err
	}
	if fbApp == nil {
		slog.Warn("Firebase sin credenciales: el aviso queda solo en la campanita")
	} else if sender, err := fbadapter.NewPushSender(ctx, fbApp); err != nil {
		slog.Error("FCM no disponible", "err", err)
	} else {
		push = sender
	}

	notifier := services.NewNotificationService(postgres.NewNotificationRepository(db), postgres.NewUserRepository(db), push)
	kenfix := services.NewKenfixService(services.KenfixDeps{
		Kenfix: postgres.NewKenfixRepository(db), Hotels: postgres.NewHotelRepository(db), Notifier: notifier,
	})
	results, err := kenfix.RunDailyNotifications(ctx)
	out, _ := json.Marshal(results)
	slog.Info("aviso diario de Ken-Fix", "results", json.RawMessage(out))
	return err
}
