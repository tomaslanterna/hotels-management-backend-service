-- Órdenes multi-hotel (fase de expansión). Todas las columnas nuevas son nullable:
-- el código anterior sigue insertando órdenes sin hotel ni número mientras
-- conviven las versiones. La migración de contracción (00099) vuelve a completar
-- los datos y recién ahí pone NOT NULL y UNIQUE.
-- Las columnas de texto viejas (applicant_name, operator_name, location,
-- failure_type, created_at, photo_base64) quedan como respaldo.

-- +goose Up
ALTER TABLE orders
    ADD COLUMN hotel_id        UUID REFERENCES hotels(id),
    ADD COLUMN number          INT,
    ADD COLUMN sector_id       UUID REFERENCES sectors(id),
    ADD COLUMN place_detail    TEXT,
    ADD COLUMN failure_type_id UUID REFERENCES failure_types(id),
    ADD COLUMN applicant_id    VARCHAR(64) REFERENCES users(id),
    ADD COLUMN assigned_to     VARCHAR(64) REFERENCES users(id),
    ADD COLUMN created_at_ts   TIMESTAMPTZ,
    ADD COLUMN updated_at      TIMESTAMPTZ,
    ADD COLUMN resolved_at     TIMESTAMPTZ;

-- Convierte texto a fecha sin fallar (las fechas viejas son texto ISO).
-- +goose StatementBegin
CREATE FUNCTION sigema_try_timestamptz(p TEXT) RETURNS TIMESTAMPTZ
LANGUAGE plpgsql STABLE AS $$
BEGIN
    RETURN p::timestamptz;
EXCEPTION WHEN others THEN
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

-- Completa los datos de las órdenes existentes. Es idempotente: la migración de
-- contracción la vuelve a llamar para las órdenes creadas por el código anterior.
-- +goose StatementBegin
CREATE FUNCTION sigema_backfill_orders() RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    v_hotel UUID := (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1);
BEGIN
    UPDATE orders SET hotel_id = v_hotel WHERE hotel_id IS NULL;

    UPDATE orders SET created_at_ts = sigema_try_timestamptz(created_at)
    WHERE created_at_ts IS NULL;
    UPDATE orders SET updated_at = created_at_ts WHERE updated_at IS NULL;

    -- número = id numérico; los ids no numéricos siguen después del máximo
    UPDATE orders SET number = id::int
    WHERE number IS NULL AND id ~ '^[0-9]{1,9}$'
      AND NOT EXISTS (SELECT 1 FROM orders o2 WHERE o2.hotel_id = orders.hotel_id AND o2.number = orders.id::int);
    WITH m AS (
        SELECT hotel_id, COALESCE(max(number), 0) AS mx FROM orders GROUP BY hotel_id
    ), x AS (
        SELECT id, hotel_id, row_number() OVER (PARTITION BY hotel_id ORDER BY created_at, id) AS rn
        FROM orders WHERE number IS NULL
    )
    UPDATE orders o SET number = m.mx + x.rn
    FROM x JOIN m ON m.hotel_id = x.hotel_id
    WHERE o.id = x.id;

    -- location "Sector - detalle" → sector_id + place_detail
    UPDATE orders o
    SET sector_id = s.id,
        place_detail = NULLIF(btrim(regexp_replace(
            substr(o.location, length(split_part(o.location, ' - ', 1)) + 4), '^Hab\.\s*', '', 'i')), '')
    FROM sectors s
    WHERE o.sector_id IS NULL
      AND s.hotel_id = o.hotel_id
      AND lower(s.name) = lower(btrim(split_part(o.location, ' - ', 1)));

    UPDATE orders o SET failure_type_id = f.id
    FROM failure_types f
    WHERE o.failure_type_id IS NULL
      AND f.hotel_id = o.hotel_id
      AND lower(f.name) = lower(btrim(o.failure_type));

    -- solicitante: nombre exacto, o "Nombre (Cargo)" como guarda el front;
    -- solo si hay un único usuario que coincide. Si no, queda null y se conserva el texto.
    UPDATE orders o SET applicant_id = m.user_id
    FROM (
        SELECT o2.id AS order_id, min(u.id) AS user_id
        FROM orders o2
        JOIN users u ON u.hotel_id = o2.hotel_id
         AND (lower(u.name) = lower(btrim(o2.applicant_name))
              OR starts_with(lower(btrim(o2.applicant_name)), lower(u.name) || ' ('))
        WHERE o2.applicant_id IS NULL
        GROUP BY o2.id
        HAVING count(*) = 1
    ) m
    WHERE o.id = m.order_id;

    UPDATE orders o SET assigned_to = m.user_id
    FROM (
        SELECT o2.id AS order_id, min(u.id) AS user_id
        FROM orders o2
        JOIN users u ON u.hotel_id = o2.hotel_id AND lower(u.name) = lower(btrim(o2.operator_name))
        WHERE o2.assigned_to IS NULL AND btrim(COALESCE(o2.operator_name, '')) <> ''
        GROUP BY o2.id
        HAVING count(*) = 1
    ) m
    WHERE o.id = m.order_id;

    INSERT INTO hotel_counters (hotel_id, name, value)
    SELECT h.id, 'ORDER', COALESCE((SELECT max(number) FROM orders WHERE hotel_id = h.id), 0)
    FROM hotels h
    ON CONFLICT (hotel_id, name) DO UPDATE SET value = GREATEST(hotel_counters.value, EXCLUDED.value);

    INSERT INTO order_events (hotel_id, order_id, kind, actor_id, actor_name, comment, created_at)
    SELECT o.hotel_id, o.id, 'CREATED', o.applicant_id, o.applicant_name, 'Orden anterior a la migración',
           COALESCE(o.created_at_ts, now())
    FROM orders o
    WHERE NOT EXISTS (SELECT 1 FROM order_events e WHERE e.order_id = o.id AND e.kind = 'CREATED');
END;
$$;
-- +goose StatementEnd

-- Numeración por hotel: número nuevo = UPDATE ... SET value = value + 1 RETURNING
-- value, en la misma transacción que el INSERT de la orden.
CREATE TABLE hotel_counters (
    hotel_id UUID NOT NULL REFERENCES hotels(id),
    name     TEXT NOT NULL,
    value    BIGINT NOT NULL DEFAULT 0 CHECK (value >= 0),
    PRIMARY KEY (hotel_id, name)
);

-- Historial de cada orden. PATCH de estado = UPDATE orders + INSERT order_events
-- en una sola transacción.
CREATE TABLE order_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id    UUID NOT NULL REFERENCES hotels(id),
    order_id    VARCHAR(64) NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('CREATED', 'STATUS_CHANGED', 'ASSIGNED', 'EDITED', 'COMMENT')),
    from_status TEXT,
    to_status   TEXT,
    assigned_to VARCHAR(64) REFERENCES users(id),
    actor_id    VARCHAR(64) REFERENCES users(id),
    actor_name  TEXT,
    comment     TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX order_events_order_idx ON order_events (order_id, created_at);
CREATE INDEX order_events_hotel_idx ON order_events (hotel_id, created_at DESC);

SELECT sigema_backfill_orders();

CREATE INDEX orders_hotel_created_idx ON orders (hotel_id, created_at_ts DESC, id DESC);
CREATE INDEX orders_hotel_status_idx ON orders (hotel_id, status);
CREATE INDEX orders_hotel_assigned_idx ON orders (hotel_id, assigned_to) WHERE assigned_to IS NOT NULL;
CREATE INDEX orders_hotel_applicant_idx ON orders (hotel_id, applicant_id) WHERE applicant_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS orders_hotel_applicant_idx;
DROP INDEX IF EXISTS orders_hotel_assigned_idx;
DROP INDEX IF EXISTS orders_hotel_status_idx;
DROP INDEX IF EXISTS orders_hotel_created_idx;
DROP TABLE IF EXISTS order_events;
DROP TABLE IF EXISTS hotel_counters;
DROP FUNCTION IF EXISTS sigema_backfill_orders();
DROP FUNCTION IF EXISTS sigema_try_timestamptz(TEXT);
ALTER TABLE orders
    DROP COLUMN IF EXISTS resolved_at,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS created_at_ts,
    DROP COLUMN IF EXISTS assigned_to,
    DROP COLUMN IF EXISTS applicant_id,
    DROP COLUMN IF EXISTS failure_type_id,
    DROP COLUMN IF EXISTS place_detail,
    DROP COLUMN IF EXISTS sector_id,
    DROP COLUMN IF EXISTS number,
    DROP COLUMN IF EXISTS hotel_id;
