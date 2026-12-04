-- Avisos dentro de la app (campanita). Expansión: tabla nueva, se aplica
-- ANTES del deploy de la API que la usa (RequiredSchemaVersion = 15).
-- Hoy se crean al resolver una orden (para quien la cargó) y al asignarla
-- (para el técnico). Los push siguen saliendo igual que antes.

-- +goose Up
CREATE TABLE notifications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id   UUID NOT NULL REFERENCES hotels(id),
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type       TEXT NOT NULL CHECK (type IN ('ORDER_RESOLVED', 'ORDER_ASSIGNED')),
    order_id   TEXT REFERENCES orders(id) ON DELETE CASCADE,
    title      TEXT NOT NULL CHECK (length(title) <= 200),
    body       TEXT NOT NULL CHECK (length(body) <= 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);

-- La lista de cada usuario, de la más nueva a la más vieja.
CREATE INDEX notifications_user_idx ON notifications (hotel_id, user_id, created_at DESC);
-- El contador de no leídas.
CREATE INDEX notifications_unread_idx ON notifications (hotel_id, user_id) WHERE read_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS notifications;
