-- Fotos de órdenes, novedades y controles. El archivo va a Firebase Storage;
-- acá solo queda la referencia (nunca base64 dentro de la base).

-- +goose Up
CREATE TABLE attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id     UUID NOT NULL REFERENCES hotels(id),
    owner_type   TEXT NOT NULL CHECK (owner_type IN ('ORDER', 'LOGBOOK', 'CONTROL_RUN')),
    owner_id     TEXT NOT NULL,
    storage_key  TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp')),
    size_bytes   INT NOT NULL CHECK (size_bytes > 0),
    uploaded_by  VARCHAR(64) REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX attachments_owner_idx ON attachments (hotel_id, owner_type, owner_id, created_at);

-- +goose Down
DROP TABLE IF EXISTS attachments;
