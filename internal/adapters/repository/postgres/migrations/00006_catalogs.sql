-- Catálogos por hotel (reemplazan a filter_options para LOCATION y FAILURE_TYPE).
-- filter_options no se borra: el código anterior la sigue leyendo.

-- +goose Up
CREATE TABLE sectors (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id   UUID NOT NULL REFERENCES hotels(id),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    position   INT NOT NULL DEFAULT 0,
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX sectors_hotel_name_key ON sectors (hotel_id, lower(name));

CREATE TABLE failure_types (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id   UUID NOT NULL REFERENCES hotels(id),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    position   INT NOT NULL DEFAULT 0,
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX failure_types_hotel_name_key ON failure_types (hotel_id, lower(name));

-- Catálogos por defecto de un hotel nuevo. Lo usa POST /v1/hotels (vía
-- sigema_provision_hotel) y se amplía con CREATE OR REPLACE en migraciones posteriores.
-- +goose StatementBegin
CREATE FUNCTION sigema_seed_hotel_catalogs(p_hotel UUID) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO sectors (hotel_id, name, position)
    SELECT p_hotel, s.name, s.pos
    FROM unnest(ARRAY[
        'Habitación', 'Cocina', 'Restaurant', 'Bar', 'Recepción', 'Sala de eventos',
        'Piscina', 'Gimnasio', 'Sala de calderas', 'Sala de bombas', 'Generador',
        'Azotea', 'Taller', 'Otro'
    ]) WITH ORDINALITY AS s(name, pos)
    ON CONFLICT (hotel_id, lower(name)) DO NOTHING;

    INSERT INTO failure_types (hotel_id, name, position)
    SELECT p_hotel, f.name, f.pos
    FROM unnest(ARRAY[
        'Baño y Fontanería', 'Aire Acondicionado y Clima', 'Iluminación y Electricidad',
        'Cama y Mobiliario', 'Cerraduras y Accesos', 'TV y Entretenimiento',
        'General / Estructural'
    ]) WITH ORDINALITY AS f(name, pos)
    ON CONFLICT (hotel_id, lower(name)) DO NOTHING;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
END;
$$;
-- +goose StatementEnd

-- Hotel inicial: primero los valores que ya existían (filter_options y órdenes),
-- en el mismo orden en que se mostraban; después los que faltan de la lista por defecto.
INSERT INTO sectors (hotel_id, name, position)
SELECT h.id, btrim(f.label), min(f.id)
FROM filter_options f
CROSS JOIN (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1) h
WHERE f.category = 'LOCATION' AND btrim(f.label) <> ''
GROUP BY h.id, btrim(f.label)
ON CONFLICT (hotel_id, lower(name)) DO NOTHING;

INSERT INTO sectors (hotel_id, name, position)
SELECT h.id, btrim(split_part(o.location, ' - ', 1)), 1000
FROM orders o
CROSS JOIN (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1) h
WHERE btrim(split_part(o.location, ' - ', 1)) <> ''
GROUP BY h.id, btrim(split_part(o.location, ' - ', 1))
ON CONFLICT (hotel_id, lower(name)) DO NOTHING;

INSERT INTO failure_types (hotel_id, name, position)
SELECT h.id, btrim(f.label), min(f.id)
FROM filter_options f
CROSS JOIN (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1) h
WHERE f.category = 'FAILURE_TYPE' AND btrim(f.label) <> ''
GROUP BY h.id, btrim(f.label)
ON CONFLICT (hotel_id, lower(name)) DO NOTHING;

INSERT INTO failure_types (hotel_id, name, position)
SELECT h.id, btrim(o.failure_type), 1000
FROM orders o
CROSS JOIN (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1) h
WHERE btrim(o.failure_type) <> ''
GROUP BY h.id, btrim(o.failure_type)
ON CONFLICT (hotel_id, lower(name)) DO NOTHING;

SELECT sigema_seed_hotel_catalogs(id) FROM hotels;

-- +goose Down
DROP FUNCTION IF EXISTS sigema_provision_hotel(UUID);
DROP FUNCTION IF EXISTS sigema_seed_hotel_catalogs(UUID);
DROP TABLE IF EXISTS failure_types;
DROP TABLE IF EXISTS sectors;
