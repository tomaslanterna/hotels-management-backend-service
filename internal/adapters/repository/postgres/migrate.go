package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	"hotels-management-backend-service/internal/adapters/repository/postgres/migrations"
)

// NewMigrator arma el proveedor de goose con las migraciones embebidas.
func NewMigrator(db *sql.DB, cfg migrations.Config, verbose bool) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectPostgres, db, migrations.FS,
		goose.WithGoMigrations(migrations.GoMigrations(cfg)...),
		goose.WithDisableGlobalRegistry(true),
		goose.WithVerbose(verbose),
	)
}

// CheckSchema verifica que la base tenga todas las migraciones aplicadas.
// La API no migra sola: si falta alguna, no arranca (las migraciones se corren
// con `go run ./cmd/migrate up`, primero en una rama de Neon).
func CheckSchema(ctx context.Context, db *sql.DB) error {
	p, err := NewMigrator(db, migrations.Config{}, false)
	if err != nil {
		return err
	}
	pending, err := p.HasPending(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo leer la versión del esquema: %w", err)
	}
	if pending {
		current, _ := p.GetDBVersion(ctx)
		return fmt.Errorf("el esquema está en la versión %d y hay migraciones pendientes: corré `go run ./cmd/migrate up`", current)
	}
	return nil
}
