-- Usuarios: hotel, contraseña y estado. Todo nullable o con default para que el
-- código anterior siga funcionando mientras conviven las dos versiones.
-- Los CHECK de rol/hotel van en la migración de contracción (tanda B).

-- +goose Up
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS hotel_id UUID REFERENCES hotels(id),
    ADD COLUMN IF NOT EXISTS password_hash TEXT,
    ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS active BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

UPDATE users
SET hotel_id = (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1)
WHERE hotel_id IS NULL AND role <> 'SUPERADMIN';

-- El login sigue siendo usuario + contraseña: el usuario es único sin importar mayúsculas.
CREATE UNIQUE INDEX users_username_lower_key ON users (lower(username));
CREATE INDEX users_hotel_name_idx ON users (hotel_id, name, id);

-- +goose Down
DROP INDEX IF EXISTS users_hotel_name_idx;
DROP INDEX IF EXISTS users_username_lower_key;
ALTER TABLE users
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS active,
    DROP COLUMN IF EXISTS must_change_password,
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS hotel_id;
