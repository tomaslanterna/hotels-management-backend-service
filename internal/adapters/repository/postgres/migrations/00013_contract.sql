-- Contracción (tanda B). Se aplica DESPUÉS de desplegar la API nueva: completa
-- lo que el código anterior haya escrito entre la tanda A y el deploy, y recién
-- ahí pone NOT NULL, UNIQUE y CHECK. No borra columnas viejas (eso va en una
-- migración posterior, cuando ya nada las lea).

-- +goose Up
SELECT sigema_backfill_orders();

-- fechas viejas ilegibles: la hora de la migración (quedan en el historial)
UPDATE orders SET created_at_ts = now() WHERE created_at_ts IS NULL;
UPDATE orders SET updated_at = created_at_ts WHERE updated_at IS NULL;

-- prioridades y estados escritos por versiones anteriores
UPDATE orders SET priority = CASE upper(btrim(priority))
        WHEN 'HIGH' THEN 'ALTA' WHEN 'MEDIUM' THEN 'MEDIA' WHEN 'LOW' THEN 'BAJA'
        ELSE upper(btrim(priority)) END
WHERE priority NOT IN ('ALTA', 'MEDIA', 'BAJA');
UPDATE orders SET status = upper(btrim(status)) WHERE status NOT IN ('PENDING', 'IN_PROGRESS', 'RESOLVED', 'REJECTED');

ALTER TABLE orders
    ALTER COLUMN hotel_id SET NOT NULL,
    ALTER COLUMN number SET NOT NULL,
    ALTER COLUMN created_at_ts SET NOT NULL,
    ADD CONSTRAINT orders_hotel_number_key UNIQUE (hotel_id, number),
    ADD CONSTRAINT orders_status_check CHECK (status IN ('PENDING', 'IN_PROGRESS', 'RESOLVED', 'REJECTED')),
    ADD CONSTRAINT orders_priority_check CHECK (priority IN ('ALTA', 'MEDIA', 'BAJA'));

-- usuarios creados por el código anterior durante el deploy
UPDATE users
SET hotel_id = (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1)
WHERE hotel_id IS NULL AND role <> 'SUPERADMIN';

ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN ('SUPERADMIN', 'ADMIN', 'TECHNICIAN', 'APPLICANT')),
    ADD CONSTRAINT users_hotel_role_check CHECK ((role = 'SUPERADMIN') = (hotel_id IS NULL));

UPDATE push_subscriptions p SET hotel_id = u.hotel_id
FROM users u
WHERE p.hotel_id IS NULL AND u.id = p.user_id AND u.hotel_id IS NOT NULL;
UPDATE push_subscriptions SET hotel_id = (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1)
WHERE hotel_id IS NULL;
ALTER TABLE push_subscriptions ALTER COLUMN hotel_id SET NOT NULL;

-- +goose Down
ALTER TABLE push_subscriptions ALTER COLUMN hotel_id DROP NOT NULL;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_hotel_role_check,
    DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_priority_check,
    DROP CONSTRAINT IF EXISTS orders_status_check,
    DROP CONSTRAINT IF EXISTS orders_hotel_number_key,
    ALTER COLUMN created_at_ts DROP NOT NULL,
    ALTER COLUMN number DROP NOT NULL,
    ALTER COLUMN hotel_id DROP NOT NULL;
