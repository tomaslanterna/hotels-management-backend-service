-- Esquema previo a las migraciones versionadas (lo que creaba InitSchemaAndSeed).
-- En producción estas tablas ya existen: todo es IF NOT EXISTS y no cambia nada.
-- En una base nueva crea el punto de partida para el resto de las migraciones.

-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    username VARCHAR(100) UNIQUE NOT NULL,
    role VARCHAR(50) NOT NULL,
    role_title VARCHAR(255) NOT NULL,
    cargo VARCHAR(255) NOT NULL,
    avatar_url TEXT NOT NULL,
    area VARCHAR(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS filter_options (
    id SERIAL PRIMARY KEY,
    category VARCHAR(50) NOT NULL,
    val VARCHAR(100) NOT NULL,
    label VARCHAR(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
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
);

CREATE TABLE IF NOT EXISTS recurring_incidents (
    id VARCHAR(64) PRIMARY KEY,
    rank INT NOT NULL,
    title VARCHAR(255) NOT NULL,
    category VARCHAR(255) NOT NULL,
    count INT NOT NULL,
    percentage INT NOT NULL,
    common_location VARCHAR(255) NOT NULL,
    avg_resolution_minutes INT NOT NULL,
    highlight_color VARCHAR(50) NOT NULL
);

CREATE TABLE IF NOT EXISTS push_subscriptions (
    id SERIAL PRIMARY KEY,
    token TEXT NOT NULL UNIQUE,
    user_id VARCHAR(64) DEFAULT '',
    user_name VARCHAR(255) DEFAULT '',
    user_role VARCHAR(50) DEFAULT '',
    user_group VARCHAR(50) DEFAULT '',
    device_type VARCHAR(50) NOT NULL DEFAULT 'android',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_id VARCHAR(64) DEFAULT '';
ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_name VARCHAR(255) DEFAULT '';
ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_role VARCHAR(50) DEFAULT '';
ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS user_group VARCHAR(50) DEFAULT '';

-- Las opciones de filtros siguen siendo necesarias para armar los catálogos por hotel
-- (migración 00006). En una base nueva se cargan las mismas que tenía el seed anterior.
INSERT INTO filter_options (category, val, label)
SELECT v.category, v.val, v.label
FROM (VALUES
    ('STATUS', 'PENDING', 'Pendiente'),
    ('STATUS', 'IN_PROGRESS', 'En Proceso'),
    ('STATUS', 'RESOLVED', 'Resuelta'),
    ('STATUS', 'REJECTED', 'Rechazada'),
    ('PRIORITY', 'ALTA', 'Alta'),
    ('PRIORITY', 'MEDIA', 'Media'),
    ('PRIORITY', 'BAJA', 'Baja')
) AS v(category, val, label)
WHERE NOT EXISTS (SELECT 1 FROM filter_options f WHERE f.category = v.category AND f.val = v.val);

-- +goose Down
-- El esquema base no se revierte: borraría los datos de producción.
SELECT 1;
