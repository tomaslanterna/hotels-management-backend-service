package postgres

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"
)

func NewDBConnection(connStr string) (*sql.DB, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("error al abrir la conexión con PostgreSQL: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("error al hacer ping a PostgreSQL (Neon): %w", err)
	}

	log.Println("🔌 Conexión exitosa a la base de datos PostgreSQL en Neon!")
	return db, nil
}

func InitSchemaAndSeed(db *sql.DB) error {
	schemaQueries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			username VARCHAR(100) UNIQUE NOT NULL,
			role VARCHAR(50) NOT NULL,
			role_title VARCHAR(255) NOT NULL,
			cargo VARCHAR(255) NOT NULL,
			avatar_url TEXT NOT NULL,
			area VARCHAR(255) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS filter_options (
			id SERIAL PRIMARY KEY,
			category VARCHAR(50) NOT NULL,
			val VARCHAR(100) NOT NULL,
			label VARCHAR(255) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS orders (
			id VARCHAR(64) PRIMARY KEY,
			created_at VARCHAR(100) NOT NULL,
			applicant_name VARCHAR(255) NOT NULL,
			priority VARCHAR(50) NOT NULL,
			location VARCHAR(255) NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'PENDING',
			description TEXT NOT NULL,
			observations TEXT NOT NULL DEFAULT '',
			failure_type VARCHAR(255) NOT NULL DEFAULT '',
			photo_base64 TEXT,
			operator_name VARCHAR(255)
		);`,
		`CREATE TABLE IF NOT EXISTS recurring_incidents (
			id VARCHAR(64) PRIMARY KEY,
			rank INT NOT NULL,
			title VARCHAR(255) NOT NULL,
			category VARCHAR(255) NOT NULL,
			count INT NOT NULL,
			percentage INT NOT NULL,
			common_location VARCHAR(255) NOT NULL,
			avg_resolution_minutes INT NOT NULL,
			highlight_color VARCHAR(50) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS push_subscriptions (
			id SERIAL PRIMARY KEY,
			token TEXT NOT NULL UNIQUE,
			user_id VARCHAR(64) DEFAULT '',
			user_name VARCHAR(255) DEFAULT '',
			user_role VARCHAR(50) DEFAULT '',
			user_group VARCHAR(50) DEFAULT '',
			device_type VARCHAR(50) NOT NULL DEFAULT 'android',
			created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_id VARCHAR(64) DEFAULT '';`,
		`ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_name VARCHAR(255) DEFAULT '';`,
		`ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_role VARCHAR(50) DEFAULT '';`,
		`ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_group VARCHAR(50) DEFAULT '';`,
	}

	for _, query := range schemaQueries {
		if _, err := db.Exec(query); err != nil {
			return fmt.Errorf("error creando esquema de tabla: %w", err)
		}
	}

	// Seed Users
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users;").Scan(&count)
	if err == nil && count == 0 {
		log.Println("🌱 Populando usuarios iniciales en PostgreSQL...")
		userSeed := `INSERT INTO users (id, name, username, role, role_title, cargo, avatar_url, area) VALUES
			('usr-colaborador', 'Ana López', 'colaborador', 'APPLICANT', 'Personal de Sector / Habitación', 'Gobernanta / Personal de Piso', 'https://api.dicebear.com/7.x/avataaars/svg?seed=Aneka', 'Habitaciones & Pisos'),
			('usr-tecnico', 'Carlos Gómez', 'tecnico', 'TECHNICIAN', 'Técnico de Mantenimiento', 'Técnico de Mantenimiento', 'https://api.dicebear.com/7.x/avataaars/svg?seed=Felix', 'Mantenimiento & Reparaciones'),
			('usr-admin', 'Juan Pérez', 'admin', 'ADMIN', 'Administrador de Mantenimiento', 'Jefe de Mantenimiento', 'https://api.dicebear.com/7.x/avataaars/svg?seed=Jasper', 'Administración General');`
		if _, err := db.Exec(userSeed); err != nil {
			log.Printf("Advertencia al poblar usuarios: %v", err)
		}
	}

	// Seed Filter Options
	err = db.QueryRow("SELECT COUNT(*) FROM filter_options;").Scan(&count)
	if err == nil && count == 0 {
		log.Println("🌱 Populando opciones de filtros en PostgreSQL...")
		filtersSeed := `INSERT INTO filter_options (category, val, label) VALUES
			('STATUS', 'PENDING', 'Pendiente'),
			('STATUS', 'IN_PROGRESS', 'En Proceso'),
			('STATUS', 'RESOLVED', 'Resuelta'),
			('STATUS', 'REJECTED', 'Rechazada'),
			('PRIORITY', 'ALTA', 'Alta'),
			('PRIORITY', 'MEDIA', 'Media'),
			('PRIORITY', 'BAJA', 'Baja'),
			('LOCATION', 'Cocina', 'Cocina'),
			('LOCATION', 'Habitación', 'Habitación'),
			('LOCATION', 'Piscina', 'Piscina'),
			('LOCATION', 'Gimnasio', 'Gimnasio'),
			('LOCATION', 'Restaurant', 'Restaurant'),
			('LOCATION', 'Bar', 'Bar'),
			('LOCATION', 'Recepción', 'Recepción'),
			('LOCATION', 'Sala de eventos', 'Sala de eventos'),
			('LOCATION', 'Generador', 'Generador'),
			('LOCATION', 'Azotea', 'Azotea'),
			('LOCATION', 'Sala de calderas', 'Sala de calderas'),
			('LOCATION', 'Sala de bombas', 'Sala de bombas'),
			('FAILURE_TYPE', 'Baño y Fontanería', 'Baño y Fontanería'),
			('FAILURE_TYPE', 'Aire Acondicionado y Clima', 'Aire Acondicionado y Clima'),
			('FAILURE_TYPE', 'Iluminación y Electricidad', 'Iluminación y Electricidad'),
			('FAILURE_TYPE', 'Cama y Mobiliario', 'Cama y Mobiliario'),
			('FAILURE_TYPE', 'Cerraduras y Accesos', 'Cerraduras y Accesos'),
			('FAILURE_TYPE', 'TV y Entretenimiento', 'TV y Entretenimiento'),
			('FAILURE_TYPE', 'General / Estructural', 'General / Estructural');`
		if _, err := db.Exec(filtersSeed); err != nil {
			log.Printf("Advertencia al poblar filtros: %v", err)
		}
	} else {
		newFilterOptions := []struct {
			category string
			val      string
			label    string
		}{
			{"STATUS", "REJECTED", "Rechazada"},
			{"LOCATION", "Generador", "Generador"},
			{"LOCATION", "Azotea", "Azotea"},
			{"LOCATION", "Sala de calderas", "Sala de calderas"},
			{"LOCATION", "Sala de bombas", "Sala de bombas"},
		}
		for _, opt := range newFilterOptions {
			_, _ = db.Exec(`INSERT INTO filter_options (category, val, label) SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT 1 FROM filter_options WHERE category=$1 AND val=$2);`, opt.category, opt.val, opt.label)
		}
	}

	// Seed Orders
	err = db.QueryRow("SELECT COUNT(*) FROM orders;").Scan(&count)
	if err == nil && count == 0 {
		log.Println("🌱 Populando órdenes iniciales en PostgreSQL...")
		ordersSeed := `INSERT INTO orders (id, created_at, applicant_name, priority, location, status, description, observations, failure_type, photo_base64, operator_name) VALUES
			('2588', '2026-07-28T10:30:00Z', 'Juan Pérez (Gobernanta)', 'ALTA', 'Habitación - 101', 'PENDING', 'Bordes de la puerta rozan al cerrar.', 'Requiere revisión urgente.', 'Cerraduras y Accesos', NULL, NULL),
			('2589', '2026-07-28T14:15:00Z', 'María García (Maid)', 'MEDIA', 'Piscina', 'IN_PROGRESS', 'Pérdida de agua cerca de la ducha de la piscina.', 'S/O.-', 'Baño y Fontanería', NULL, 'Carlos Gómez');`
		if _, err := db.Exec(ordersSeed); err != nil {
			log.Printf("Advertencia al poblar órdenes: %v", err)
		}
	}

	// Seed Recurring Incidents
	err = db.QueryRow("SELECT COUNT(*) FROM recurring_incidents;").Scan(&count)
	if err == nil && count == 0 {
		log.Println("🌱 Populando incidencias recurrentes en PostgreSQL...")
		incidentsSeed := `INSERT INTO recurring_incidents (id, rank, title, category, count, percentage, common_location, avg_resolution_minutes, highlight_color) VALUES
			('inc-1', 1, 'Fuga de agua / inodoro goteando', 'Baño y Fontanería', 34, 38, 'Habitaciones Pisos 1 y 2', 40, 'RED'),
			('inc-2', 2, 'Aire acondicionado no enfría / split ruidoso', 'Aire Acondicionado y Clima', 22, 25, 'Habitaciones Piso 3 y Gym', 65, 'YELLOW');`
		if _, err := db.Exec(incidentsSeed); err != nil {
			log.Printf("Advertencia al poblar incidencias: %v", err)
		}
	}

	return nil
}
