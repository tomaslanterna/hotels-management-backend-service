-- Ken-Fix: plan de revisión preventiva de habitaciones. Expansión: tablas
-- nuevas, CHECK ampliados y un paso más en sigema_provision_hotel. Se aplica
-- ANTES del deploy de la API que la usa (RequiredSchemaVersion = 17); la API
-- anterior no la toca.
--
-- No se cargan habitaciones de ningún hotel: el catálogo se arma desde la app
-- (Ken-Fix → Plan → Catálogo de habitaciones) o con el importador.

-- +goose Up
CREATE TABLE kenfix_settings (
    hotel_id                 UUID PRIMARY KEY REFERENCES hotels(id),
    cycle_months             SMALLINT NOT NULL DEFAULT 6 CHECK (cycle_months BETWEEN 1 AND 24),
    alert_days               SMALLINT NOT NULL DEFAULT 30 CHECK (alert_days BETWEEN 0 AND 180),
    min_days_between_reviews SMALLINT NOT NULL DEFAULT 14 CHECK (min_days_between_reviews BETWEEN 0 AND 90),
    arrival_cutoff           TIME NOT NULL DEFAULT '12:00',
    block_release_time       TIME NOT NULL DEFAULT '12:00',
    stale_unscheduled_days   SMALLINT NOT NULL DEFAULT 7 CHECK (stale_unscheduled_days BETWEEN 1 AND 90),
    checklist_items          JSONB NOT NULL CHECK (jsonb_typeof(checklist_items) = 'array'),
    last_block_export_at     TIMESTAMPTZ,
    last_daily_push_on       DATE,      -- día local del último aviso push "se bloquean hoy"
    updated_at               TIMESTAMPTZ,
    updated_by               VARCHAR(64) REFERENCES users(id)
);

CREATE TABLE kenfix_rooms (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id       UUID NOT NULL REFERENCES hotels(id),
    number         INT NOT NULL CHECK (number BETWEEN 1 AND 99999),
    frequency      SMALLINT NOT NULL DEFAULT 1 CHECK (frequency BETWEEN 1 AND 3),
    out_of_service BOOLEAN NOT NULL DEFAULT false,
    usage_nights   INT CHECK (usage_nights >= 0),  -- dato interno para ordenar: nunca se muestra
    notes          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (hotel_id, number)
);

CREATE TABLE kenfix_reviews (
    id             UUID PRIMARY KEY,  -- lo genera el cliente: un reintento no duplica
    hotel_id       UUID NOT NULL REFERENCES hotels(id),
    room_id        UUID NOT NULL REFERENCES kenfix_rooms(id),
    review_date    DATE NOT NULL,     -- día local del hotel
    status         TEXT NOT NULL CHECK (status IN ('OK', 'OCCUPIED', 'BLOCK_PENDING', 'BLOCK_IMMEDIATE', 'PENDING_REVIEW')),
    block_priority TEXT CHECK (block_priority IN ('ALTA', 'MEDIA', 'BAJA')),
    block_date     DATE,
    details        TEXT NOT NULL DEFAULT '',
    checklist      JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(checklist) = 'array'),
    created_by     VARCHAR(64) NOT NULL REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     VARCHAR(64) REFERENCES users(id),
    updated_at     TIMESTAMPTZ,
    -- la prioridad y la fecha de bloqueo solo van con un bloqueo
    CHECK (status IN ('BLOCK_PENDING', 'BLOCK_IMMEDIATE') OR (block_priority IS NULL AND block_date IS NULL)),
    CHECK (status <> 'BLOCK_IMMEDIATE' OR block_date IS NULL)
);
CREATE INDEX kenfix_reviews_hotel_room_idx ON kenfix_reviews (hotel_id, room_id, review_date DESC, created_at DESC);
CREATE INDEX kenfix_reviews_hotel_date_idx ON kenfix_reviews (hotel_id, review_date DESC);

CREATE TABLE kenfix_blocks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id         UUID NOT NULL REFERENCES hotels(id),
    room_id          UUID NOT NULL REFERENCES kenfix_rooms(id),
    origin_review_id UUID REFERENCES kenfix_reviews(id) ON DELETE SET NULL,
    immediate        BOOLEAN NOT NULL DEFAULT false,
    priority         TEXT NOT NULL DEFAULT 'MEDIA' CHECK (priority IN ('ALTA', 'MEDIA', 'BAJA')),
    details          TEXT NOT NULL DEFAULT '',
    detected_on      DATE NOT NULL,
    block_date       DATE,              -- la da recepción; NULL = "Sin fecha"
    return_date      DATE,              -- "To" del reporte Out of Order (devolución)
    status           TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'DONE', 'CANCELLED')),
    closed_at        TIMESTAMPTZ,
    closed_by        VARCHAR(64) REFERENCES users(id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- TODO(ken-fix): un bloqueo podría generar una orden de servicio (order_id
    -- nullable). Todavía no se agrega.
    CHECK ((status = 'OPEN') = (closed_at IS NULL))
);
-- Un solo bloqueo abierto por habitación: una revisión nueva con problemas
-- actualiza el que ya está abierto.
CREATE UNIQUE INDEX kenfix_blocks_open_room_idx ON kenfix_blocks (hotel_id, room_id) WHERE status = 'OPEN';
CREATE INDEX kenfix_blocks_hotel_status_idx ON kenfix_blocks (hotel_id, status, closed_at DESC);

CREATE TABLE kenfix_vacancy_lists (
    hotel_id  UUID NOT NULL REFERENCES hotels(id),
    list_date DATE NOT NULL,  -- día local del hotel
    loaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    loaded_by VARCHAR(64) NOT NULL REFERENCES users(id),
    items     JSONB NOT NULL CHECK (jsonb_typeof(items) = 'array'),
    PRIMARY KEY (hotel_id, list_date)
);

CREATE TABLE kenfix_audit_log (
    id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id  UUID NOT NULL REFERENCES hotels(id),
    entity    TEXT NOT NULL CHECK (entity IN ('REVIEW', 'BLOCK', 'ROOM', 'SETTINGS', 'VACANCY')),
    entity_id TEXT NOT NULL,
    room      INT,
    action    TEXT NOT NULL,
    summary   TEXT NOT NULL DEFAULT '' CHECK (length(summary) <= 1000),
    actor_id  VARCHAR(64) NOT NULL REFERENCES users(id),
    at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX kenfix_audit_log_hotel_idx ON kenfix_audit_log (hotel_id, at DESC, id DESC);

-- Fotos de las revisiones: la misma tabla que órdenes, novedades y controles.
ALTER TABLE attachments DROP CONSTRAINT attachments_owner_type_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_owner_type_check
    CHECK (owner_type IN ('ORDER', 'LOGBOOK', 'CONTROL_RUN', 'KENFIX_REVIEW'));

-- Aviso de la campanita "se bloquean hoy" (sin orden asociada).
ALTER TABLE notifications DROP CONSTRAINT notifications_type_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_type_check
    CHECK (type IN ('ORDER_RESOLVED', 'ORDER_ASSIGNED', 'KENFIX_BLOCKS_TODAY'));

-- +goose StatementBegin
CREATE FUNCTION sigema_seed_hotel_kenfix(p_hotel UUID) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO kenfix_settings (hotel_id, checklist_items)
    VALUES (p_hotel, '["Puerta, marco y cerradura", "Piso y zócalos", "Pintura", "Muebles y fieltros", "Cortina roller",
                      "Iluminación", "Enchufes y TV", "Baño: pastina y sellados", "Baño: sarro en rosetas y grifería",
                      "Desagües y pérdidas", "Ventilación y extractor", "Aire acondicionado", "Ventana", "Caja fuerte"]'::jsonb)
    ON CONFLICT (hotel_id) DO NOTHING;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
    PERFORM sigema_seed_hotel_controls(p_hotel);
    PERFORM sigema_seed_hotel_meters(p_hotel);
    PERFORM sigema_seed_hotel_pool(p_hotel);
    PERFORM sigema_seed_hotel_kenfix(p_hotel);
END;
$$;
-- +goose StatementEnd

SELECT sigema_seed_hotel_kenfix(id) FROM hotels;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
    PERFORM sigema_seed_hotel_controls(p_hotel);
    PERFORM sigema_seed_hotel_meters(p_hotel);
    PERFORM sigema_seed_hotel_pool(p_hotel);
END;
$$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS sigema_seed_hotel_kenfix(UUID);

DELETE FROM notifications WHERE type = 'KENFIX_BLOCKS_TODAY';
ALTER TABLE notifications DROP CONSTRAINT notifications_type_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_type_check
    CHECK (type IN ('ORDER_RESOLVED', 'ORDER_ASSIGNED'));

DELETE FROM attachments WHERE owner_type = 'KENFIX_REVIEW';
ALTER TABLE attachments DROP CONSTRAINT attachments_owner_type_check;
ALTER TABLE attachments ADD CONSTRAINT attachments_owner_type_check
    CHECK (owner_type IN ('ORDER', 'LOGBOOK', 'CONTROL_RUN'));

DROP TABLE IF EXISTS kenfix_audit_log;
DROP TABLE IF EXISTS kenfix_vacancy_lists;
DROP TABLE IF EXISTS kenfix_blocks;
DROP TABLE IF EXISTS kenfix_reviews;
DROP TABLE IF EXISTS kenfix_rooms;
DROP TABLE IF EXISTS kenfix_settings;
