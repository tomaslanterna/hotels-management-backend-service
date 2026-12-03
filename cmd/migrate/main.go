// Comando de migraciones de SIGEMA.
//
//	go run ./cmd/migrate status
//	go run ./cmd/migrate up
//	go run ./cmd/migrate up-to 11
//	go run ./cmd/migrate down          # revierte la última
//	go run ./cmd/migrate down-to 6
//	go run ./cmd/migrate seed          # datos de ejemplo (nunca con APP_ENV=production)
//	go run ./cmd/migrate create-superadmin
//
// Variables: DATABASE_URL (requerida). Para `up` sobre una base con datos previos:
// INITIAL_HOTEL_NAME, INITIAL_HOTEL_ROOMS, INITIAL_HOTEL_SLUG (opcional),
// INITIAL_HOTEL_CITY (opcional) y MIGRATION_TEMP_PASSWORD. Para create-superadmin:
// SUPERADMIN_USERNAME, SUPERADMIN_NAME y SUPERADMIN_PASSWORD (temporal: se pide
// cambiarla en el primer login).
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/adapters/repository/postgres"
	"hotels-management-backend-service/internal/adapters/repository/postgres/migrations"
	"hotels-management-backend-service/internal/adapters/security"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("uso: migrate status|up|up-to N|down|down-to N|seed|create-superadmin")
	}
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		log.Fatal("falta DATABASE_URL")
	}
	db, err := postgres.NewDBConnection(connStr)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	hasher := security.NewBcryptHasher(0)
	rooms, _ := strconv.Atoi(os.Getenv("INITIAL_HOTEL_ROOMS"))
	cfg := migrations.Config{
		InitialHotelName:  os.Getenv("INITIAL_HOTEL_NAME"),
		InitialHotelSlug:  os.Getenv("INITIAL_HOTEL_SLUG"),
		InitialHotelCity:  os.Getenv("INITIAL_HOTEL_CITY"),
		InitialHotelRooms: rooms,
		TempPassword:      os.Getenv("MIGRATION_TEMP_PASSWORD"),
		HashPassword:      hasher.Hash,
	}
	p, err := postgres.NewMigrator(db, cfg, true)
	if err != nil {
		log.Fatal(err)
	}

	argN := func() int64 {
		if len(os.Args) < 3 {
			log.Fatalf("%s necesita una versión", os.Args[1])
		}
		n, err := strconv.ParseInt(os.Args[2], 10, 64)
		if err != nil {
			log.Fatalf("versión inválida: %s", os.Args[2])
		}
		return n
	}

	switch os.Args[1] {
	case "status":
		st, err := p.Status(ctx)
		if err != nil {
			log.Fatal(err)
		}
		for _, s := range st {
			applied := "pendiente"
			if !s.AppliedAt.IsZero() {
				applied = s.AppliedAt.Format(time.RFC3339)
			}
			fmt.Printf("%05d  %-40s %s\n", s.Source.Version, baseName(s.Source.Path), applied)
		}
	case "up":
		_, err = p.Up(ctx)
	case "up-to":
		_, err = p.UpTo(ctx, argN())
	case "down":
		_, err = p.Down(ctx)
	case "down-to":
		_, err = p.DownTo(ctx, argN())
	case "seed":
		if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
			log.Fatal("el seed de desarrollo no corre con APP_ENV=production")
		}
		err = postgres.RunDevSeed(ctx, db, hasher.Hash)
		if err == nil {
			fmt.Printf("seed cargado. Contraseña de todos los usuarios: %s\n", postgres.DevSeedPassword)
		}
	case "create-superadmin":
		err = createSuperadmin(ctx, db, hasher)
	default:
		log.Fatalf("comando desconocido: %s", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
	if v, err := p.GetDBVersion(ctx); err == nil {
		fmt.Printf("versión del esquema: %d\n", v)
	}
}

func createSuperadmin(ctx context.Context, db *sql.DB, hasher *security.BcryptHasher) error {
	username := strings.TrimSpace(os.Getenv("SUPERADMIN_USERNAME"))
	name := strings.TrimSpace(os.Getenv("SUPERADMIN_NAME"))
	password := os.Getenv("SUPERADMIN_PASSWORD")
	if username == "" || name == "" || len(password) < 8 {
		return fmt.Errorf("definí SUPERADMIN_USERNAME, SUPERADMIN_NAME y SUPERADMIN_PASSWORD (mínimo 8 caracteres)")
	}
	hash, err := hasher.Hash(password)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO users (id, hotel_id, name, username, role, role_title, cargo, avatar_url, area, password_hash, must_change_password)
		VALUES ($1, NULL, $2, $3, 'SUPERADMIN', 'Superadministrador', 'Soporte', '', 'Plataforma', $4, true)`,
		uuid.NewString(), name, username, hash)
	if err != nil {
		return fmt.Errorf("no se pudo crear el superadmin: %w", err)
	}
	fmt.Printf("superadmin %q creado; tiene que cambiar la contraseña en el primer login\n", username)
	return nil
}

func baseName(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
