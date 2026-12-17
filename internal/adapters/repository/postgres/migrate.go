package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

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

// RequiredSchemaVersion es la última migración de expansión que necesita esta
// versión de la API. Las posteriores (contracción, ej. 00013) se aplican
// DESPUÉS del deploy, con la API nueva ya andando (00014, de expansión, va
// después de 00013 porque 00013 ya estaba aplicada; 00015 agrega la tabla de
// avisos; 00016, la habitación fuera de servicio de las órdenes; 00017, Ken-Fix). Al agregar
// una migración de expansión, subí este número.
const RequiredSchemaVersion = 17

// CheckSchema verifica que la base tenga al menos RequiredSchemaVersion.
// La API no migra sola: si falta alguna, no arranca (las migraciones se corren
// con `go run ./cmd/migrate up-to N`, primero en una rama de Neon).
func CheckSchema(ctx context.Context, db *sql.DB) error {
	p, err := NewMigrator(db, migrations.Config{}, false)
	if err != nil {
		return err
	}
	current, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo leer la versión del esquema: %w", err)
	}
	if current < RequiredSchemaVersion {
		return fmt.Errorf("el esquema está en la versión %d y la API necesita la %d: corré `go run ./cmd/migrate up-to %d`",
			current, RequiredSchemaVersion, RequiredSchemaVersion)
	}
	if pending, err := p.HasPending(ctx); err == nil && pending {
		slog.Warn("hay migraciones de contracción pendientes (se aplican después del deploy)", "schema_version", current)
	}
	return nil
}
