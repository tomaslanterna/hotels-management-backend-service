// Package migrations contiene las migraciones versionadas del esquema (goose).
//
// Las migraciones .sql se embeben en el binario. Las que necesitan datos que no
// pueden quedar en git (nombre del hotel inicial, contraseña temporal) son
// migraciones Go que reciben esos valores por Config, leídos de variables de
// entorno por cmd/migrate.
//
// Reglas:
//   - Nunca se edita una migración ya aplicada en producción: se agrega otra.
//   - Pasos seguros: columnas nullable → completar datos → NOT NULL / FKs en una
//     migración posterior. Las columnas viejas no se borran en la misma migración.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/pressly/goose/v3"
	"golang.org/x/text/unicode/norm"
)

//go:embed *.sql
var FS embed.FS

// Config son los valores externos que usan las migraciones Go.
type Config struct {
	// Hotel al que se asignan los datos que ya existían (usuarios, órdenes, ...).
	InitialHotelName  string
	InitialHotelSlug  string
	InitialHotelCity  string
	InitialHotelRooms int
	// Contraseña temporal para usuarios que todavía no tienen una.
	TempPassword string
	// HashPassword genera el hash (bcrypt) de una contraseña.
	HashPassword func(string) (string, error)
}

// GoMigrations devuelve las migraciones Go con su configuración.
func GoMigrations(cfg Config) []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(3,
			&goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return initialHotelUp(ctx, tx, cfg) }},
			&goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return nil }},
		),
		goose.NewGoMigration(5,
			&goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return tempPasswordsUp(ctx, tx, cfg) }},
			&goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return nil }},
		),
	}
}

// 00003: crea el hotel inicial si hay datos previos sin hotel.
// En una base nueva (sin usuarios ni órdenes) no hace nada.
func initialHotelUp(ctx context.Context, tx *sql.Tx, cfg Config) error {
	var hotels, legacyRows int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM hotels`).Scan(&hotels); err != nil {
		return err
	}
	if hotels > 0 {
		return nil
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM orders) + (SELECT count(*) FROM push_subscriptions)`,
	).Scan(&legacyRows); err != nil {
		return err
	}
	if legacyRows == 0 {
		return nil
	}

	name := strings.TrimSpace(cfg.InitialHotelName)
	if name == "" || cfg.InitialHotelRooms <= 0 {
		return errors.New("hay datos sin hotel: definí INITIAL_HOTEL_NAME e INITIAL_HOTEL_ROOMS para crear el hotel inicial")
	}
	slug := cfg.InitialHotelSlug
	if slug == "" {
		slug = Slugify(name)
	}
	if !slugRe.MatchString(slug) {
		return fmt.Errorf("slug de hotel inválido: %q", slug)
	}
	var city any
	if c := strings.TrimSpace(cfg.InitialHotelCity); c != "" {
		city = c
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO hotels (name, slug, city, total_rooms) VALUES ($1, $2, $3, $4)`,
		name, slug, city, cfg.InitialHotelRooms)
	return err
}

// 00005: contraseña temporal (bcrypt) para los usuarios sin contraseña.
func tempPasswordsUp(ctx context.Context, tx *sql.Tx, cfg Config) error {
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE password_hash IS NULL`).Scan(&pending); err != nil {
		return err
	}
	if pending == 0 {
		return nil
	}
	if len(cfg.TempPassword) < 8 {
		return fmt.Errorf("hay %d usuarios sin contraseña: definí MIGRATION_TEMP_PASSWORD (mínimo 8 caracteres)", pending)
	}
	if cfg.HashPassword == nil {
		return errors.New("migración 00005: falta HashPassword")
	}
	hash, err := cfg.HashPassword(cfg.TempPassword)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, must_change_password = true, updated_at = now() WHERE password_hash IS NULL`,
		hash)
	return err
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Slugify convierte "Hotel Cottage Montevideo" en "hotel-cottage-montevideo".
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// tildes y diéresis
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
