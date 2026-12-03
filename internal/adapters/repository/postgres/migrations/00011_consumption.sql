-- Consumos: lectura diaria de medidores (gas, agua) y habitaciones ocupadas.
-- El consumo NO se guarda: se calcula con LEAD() (lectura siguiente − lectura
-- del día) y por habitación = consumo / habitaciones ocupadas.

-- +goose Up
CREATE TABLE meters (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id   UUID NOT NULL REFERENCES hotels(id),
    kind       TEXT NOT NULL CHECK (kind IN ('GAS', 'WATER', 'ELECTRICITY')),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    unit       TEXT NOT NULL,
    position   INT NOT NULL DEFAULT 0,
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX meters_hotel_name_key ON meters (hotel_id, lower(name));

CREATE TABLE consumption_readings (
    id             UUID PRIMARY KEY,  -- lo genera el cliente: un reintento no duplica
    hotel_id       UUID NOT NULL REFERENCES hotels(id),
    local_date     DATE NOT NULL,     -- día de la lectura en la zona horaria del hotel
    occupied_rooms INT NOT NULL CHECK (occupied_rooms >= 0),
    recorded_by    VARCHAR(64) NOT NULL REFERENCES users(id),
    recorded_at    TIMESTAMPTZ NOT NULL,
    notes          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT consumption_readings_hotel_local_date_key UNIQUE (hotel_id, local_date)
);

CREATE TABLE meter_readings (
    reading_id     UUID NOT NULL REFERENCES consumption_readings(id) ON DELETE CASCADE,
    hotel_id       UUID NOT NULL REFERENCES hotels(id),
    meter_id       UUID NOT NULL REFERENCES meters(id),
    value          NUMERIC(14, 2) NOT NULL CHECK (value >= 0),
    -- el medidor se cambió: esta lectura puede ser menor que la anterior y no
    -- se calcula consumo entre las dos
    meter_replaced BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (reading_id, meter_id)
);
CREATE INDEX meter_readings_hotel_meter_idx ON meter_readings (hotel_id, meter_id);

-- +goose StatementBegin
CREATE FUNCTION sigema_seed_hotel_meters(p_hotel UUID) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO meters (hotel_id, kind, name, unit, position)
    VALUES (p_hotel, 'GAS', 'Gas', 'm³', 1),
           (p_hotel, 'WATER', 'Agua', 'm³', 2)
    ON CONFLICT DO NOTHING;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
    PERFORM sigema_seed_hotel_controls(p_hotel);
    PERFORM sigema_seed_hotel_meters(p_hotel);
END;
$$;
-- +goose StatementEnd

SELECT sigema_seed_hotel_meters(id) FROM hotels;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
    PERFORM sigema_seed_hotel_controls(p_hotel);
END;
$$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS sigema_seed_hotel_meters(UUID);
DROP TABLE IF EXISTS meter_readings;
DROP TABLE IF EXISTS consumption_readings;
DROP TABLE IF EXISTS meters;
