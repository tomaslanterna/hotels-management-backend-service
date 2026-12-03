package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

// DevSeedPassword es la contraseña de todos los usuarios del seed de desarrollo.
// Solo existe en bases de desarrollo: cmd/migrate se niega a correr el seed con
// APP_ENV=production.
const DevSeedPassword = "sigema-dev-123"

// RunDevSeed carga datos de ejemplo: dos hoteles con usuarios de cada rol, para
// probar la separación entre hoteles. Es idempotente.
func RunDevSeed(ctx context.Context, db *sql.DB, hash func(string) (string, error)) error {
	pwd, err := hash(DevSeedPassword)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	hotels := []struct {
		id, name, slug, city string
		rooms                int
	}{
		{"11111111-1111-4111-8111-111111111111", "Hotel Demo Centro", "demo-centro", "Montevideo", 92},
		{"22222222-2222-4222-8222-222222222222", "Hotel Demo Playa", "demo-playa", "Punta del Este", 40},
	}
	for _, h := range hotels {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO hotels (id, name, slug, city, total_rooms) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
			h.id, h.name, h.slug, h.city, h.rooms); err != nil {
			return fmt.Errorf("seed hotel %s: %w", h.slug, err)
		}
		if _, err := tx.ExecContext(ctx, `SELECT sigema_provision_hotel($1)`, h.id); err != nil {
			return fmt.Errorf("seed catálogos %s: %w", h.slug, err)
		}
	}

	users := []struct{ id, hotel, name, username, role, roleTitle, cargo, area string }{
		{"usr-superadmin", "", "Soporte SIGEMA", "superadmin", "SUPERADMIN", "Superadministrador", "Soporte", "Plataforma"},
		{"usr-admin", hotels[0].id, "Juan Pérez", "admin", "ADMIN", "Administrador de Mantenimiento", "Jefe de Mantenimiento", "Administración General"},
		{"usr-tecnico", hotels[0].id, "Carlos Gómez", "tecnico", "TECHNICIAN", "Técnico de Mantenimiento", "Técnico de Mantenimiento", "Mantenimiento & Reparaciones"},
		{"usr-colaborador", hotels[0].id, "Ana López", "colaborador", "APPLICANT", "Personal de Sector / Habitación", "Gobernanta / Personal de Piso", "Habitaciones & Pisos"},
		// operadores de la planilla de la piscina (devseed_pool.go)
		{"usr-alvaro", hotels[0].id, "Álvaro Ferreira", "alvaro.ferreira", "TECHNICIAN", "Técnico de Mantenimiento", "Técnico de Mantenimiento", "Mantenimiento & Reparaciones"},
		{"usr-npintos", hotels[0].id, "N. Pintos", "n.pintos", "TECHNICIAN", "Técnico de Mantenimiento", "Técnico de Mantenimiento", "Mantenimiento & Reparaciones"},
		{"usr-emiliano", hotels[0].id, "Emiliano Rodríguez", "emiliano.rodriguez", "TECHNICIAN", "Técnico de Mantenimiento", "Técnico de Mantenimiento", "Mantenimiento & Reparaciones"},
		{"usr-admin-playa", hotels[1].id, "Lucía Martínez", "admin.playa", "ADMIN", "Administrador de Mantenimiento", "Jefa de Mantenimiento", "Administración General"},
		{"usr-tecnico-playa", hotels[1].id, "Diego Silva", "tecnico.playa", "TECHNICIAN", "Técnico de Mantenimiento", "Técnico de Mantenimiento", "Mantenimiento & Reparaciones"},
	}
	for _, u := range users {
		var hotel any
		if u.hotel != "" {
			hotel = u.hotel
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO users (id, hotel_id, name, username, role, role_title, cargo, avatar_url, area, password_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $10, $8, $9)
			ON CONFLICT (id) DO NOTHING`,
			u.id, hotel, u.name, u.username, u.role, u.roleTitle, u.cargo, u.area, pwd,
			"https://api.dicebear.com/7.x/avataaars/svg?seed="+u.username); err != nil {
			return fmt.Errorf("seed usuario %s: %w", u.username, err)
		}
	}

	for _, step := range devSeedSteps {
		if err := step(ctx, tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// devSeedSteps agrega datos de ejemplo de cada módulo (órdenes, controles, ...).
var devSeedSteps []func(context.Context, *sql.Tx) error
