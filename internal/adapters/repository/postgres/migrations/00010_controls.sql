-- Equipos y controles: check list diario, rutina de agua caliente (SAC) con
-- piscina, y estándares (rangos normales de cada ítem).

-- +goose Up
CREATE TABLE equipment (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id   UUID NOT NULL REFERENCES hotels(id),
    system     TEXT NOT NULL CHECK (system IN ('ELECTRICAL', 'PUMPS', 'FIRE', 'HVAC', 'HOT_WATER', 'SOLAR', 'POOL')),
    code       TEXT CHECK (code IS NULL OR btrim(code) <> ''),
    name       TEXT NOT NULL CHECK (btrim(name) <> ''),
    sector_id  UUID REFERENCES sectors(id),
    active     BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX equipment_hotel_name_key ON equipment (hotel_id, lower(name));
CREATE UNIQUE INDEX equipment_hotel_code_key ON equipment (hotel_id, code) WHERE code IS NOT NULL;

CREATE TABLE control_templates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id        UUID NOT NULL REFERENCES hotels(id),
    type            TEXT NOT NULL CHECK (type IN ('DAILY_CHECKLIST', 'HOT_WATER_ROUTINE')),
    name            TEXT NOT NULL CHECK (btrim(name) <> ''),
    -- turnos en los que se espera el control (para «Rutinas de hoy x de 3»)
    expected_shifts TEXT[] NOT NULL CHECK (cardinality(expected_shifts) > 0
                        AND expected_shifts <@ ARRAY['MORNING', 'AFTERNOON', 'NIGHT']),
    active          BOOLEAN NOT NULL DEFAULT true,
    version         INT NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX control_templates_hotel_name_key ON control_templates (hotel_id, type, lower(name));

CREATE TABLE control_template_items (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hotel_id      UUID NOT NULL REFERENCES hotels(id),
    template_id   UUID NOT NULL REFERENCES control_templates(id) ON DELETE CASCADE,
    key           TEXT NOT NULL,   -- clave estable para el front (ej. "temp:C1", "status:C1", "pump:BSC1")
    section       TEXT NOT NULL,   -- ej. 'Bombas', 'Principal', 'Solar', 'Piscina'
    equipment_id  UUID REFERENCES equipment(id),
    label         TEXT NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('STATE', 'NUMBER', 'TEXT')),
    state_options TEXT CHECK (state_options IN ('ON_OFF', 'IN_SERVICE')),
    unit          TEXT,
    normal_min    NUMERIC,         -- normal_min / normal_max = «Estándares»
    normal_max    NUMERIC,
    position      INT NOT NULL DEFAULT 0,
    active        BOOLEAN NOT NULL DEFAULT true,
    UNIQUE (template_id, key),
    CHECK ((kind = 'STATE') = (state_options IS NOT NULL)),
    CHECK (kind = 'NUMBER' OR (normal_min IS NULL AND normal_max IS NULL)),
    CHECK (normal_min IS NULL OR normal_max IS NULL OR normal_min <= normal_max)
);
CREATE INDEX control_template_items_hotel_template_idx ON control_template_items (hotel_id, template_id, position);
CREATE INDEX control_template_items_template_idx ON control_template_items (template_id);

CREATE TABLE control_runs (
    id               UUID PRIMARY KEY,  -- lo genera el cliente: un reintento no duplica
    hotel_id         UUID NOT NULL REFERENCES hotels(id),
    template_id      UUID NOT NULL REFERENCES control_templates(id),
    template_version INT NOT NULL,
    operator_id      VARCHAR(64) NOT NULL REFERENCES users(id),
    shift            TEXT NOT NULL CHECK (shift IN ('MORNING', 'AFTERNOON', 'NIGHT')),
    performed_at     TIMESTAMPTZ NOT NULL,
    local_date       DATE NOT NULL,     -- fecha del día en la zona horaria del hotel
    notes            TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX control_runs_hotel_template_idx ON control_runs (hotel_id, template_id, performed_at DESC, id DESC);
CREATE INDEX control_runs_hotel_performed_idx ON control_runs (hotel_id, performed_at DESC, id DESC);
CREATE INDEX control_runs_hotel_date_idx ON control_runs (hotel_id, local_date);

CREATE TABLE control_values (
    run_id       UUID NOT NULL REFERENCES control_runs(id) ON DELETE CASCADE,
    hotel_id     UUID NOT NULL REFERENCES hotels(id),
    item_id      UUID NOT NULL REFERENCES control_template_items(id),
    state        TEXT CHECK (state IN ('ON', 'OFF', 'IN_SERVICE', 'OUT_OF_SERVICE')),
    number       NUMERIC,
    text         TEXT,
    normal_min   NUMERIC,   -- copia del estándar vigente al guardar
    normal_max   NUMERIC,
    out_of_range BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (run_id, item_id)
);
CREATE INDEX control_values_hotel_item_idx ON control_values (hotel_id, item_id);

-- Agrega un ítem buscando el equipo por código.
-- +goose StatementBegin
CREATE FUNCTION sigema_add_control_item(
    p_hotel UUID, p_template UUID, p_key TEXT, p_section TEXT, p_equipment_code TEXT, p_label TEXT,
    p_kind TEXT, p_state_options TEXT, p_unit TEXT, p_min NUMERIC, p_max NUMERIC, p_position INT
) RETURNS void LANGUAGE sql AS $$
    INSERT INTO control_template_items (hotel_id, template_id, key, section, equipment_id, label, kind, state_options, unit, normal_min, normal_max, position)
    VALUES (p_hotel, p_template, p_key, p_section,
            (SELECT id FROM equipment WHERE hotel_id = p_hotel AND code = p_equipment_code),
            p_label, p_kind, p_state_options, p_unit, p_min, p_max, p_position)
    ON CONFLICT (template_id, key) DO NOTHING;
$$;
-- +goose StatementEnd

-- Equipos y plantillas iniciales (lo que muestra el diseño). Idempotente.
-- +goose StatementBegin
CREATE FUNCTION sigema_seed_hotel_controls(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    v_check UUID;
    v_sac   UUID;
    r       RECORD;
    i       INT := 0;
BEGIN
    INSERT INTO equipment (hotel_id, system, code, name, sector_id)
    SELECT p_hotel, e.system, e.code, e.name,
           (SELECT id FROM sectors s WHERE s.hotel_id = p_hotel AND lower(s.name) = lower(e.sector))
    FROM (VALUES
        ('ELECTRICAL', 'TG',      'Tablero general',               'Generador'),
        ('ELECTRICAL', 'GEN',     'Generador',                     'Generador'),
        ('PUMPS',      'B-PRES',  'Bomba de presurización',        'Sala de bombas'),
        ('PUMPS',      'B-ELEV',  'Bombas elevadoras',             'Sala de bombas'),
        ('PUMPS',      'B-CLOA',  'Bomba cloacal',                 'Sala de bombas'),
        ('PUMPS',      'B-DESA',  'Bomba de desagote',             'Sala de bombas'),
        ('FIRE',       'INC-J',   'Bomba jockey (incendio)',       'Sala de bombas'),
        ('FIRE',       'INC-P',   'Bomba principal (incendio)',    'Sala de bombas'),
        ('HVAC',       'AA',      'Aire acondicionado',            'Azotea'),
        ('HVAC',       'INY',     'Inyección de aire',             'Azotea'),
        ('HVAC',       'EXT',     'Extracción de aire',            'Azotea'),
        ('HOT_WATER',  'C1',      'Caldera C1',                    'Sala de calderas'),
        ('HOT_WATER',  'C2',      'Caldera C2',                    'Sala de calderas'),
        ('HOT_WATER',  'T3',      'Tanque T3',                     'Sala de calderas'),
        ('HOT_WATER',  'T4',      'Tanque T4',                     'Sala de calderas'),
        ('HOT_WATER',  'BC',      'Bomba de calor',                'Sala de calderas'),
        ('HOT_WATER',  'ACS',     'Salida ACS',                    'Sala de calderas'),
        ('HOT_WATER',  'OSE',     'Conexión OSE',                  'Sala de calderas'),
        ('HOT_WATER',  'BSC1',    'Bomba BSC1',                    'Sala de calderas'),
        ('HOT_WATER',  'BSC2',    'Bomba BSC2',                    'Sala de calderas'),
        ('HOT_WATER',  'BSC3',    'Bomba BSC3',                    'Sala de calderas'),
        ('HOT_WATER',  'BPC1',    'Bomba BPC1',                    'Sala de calderas'),
        ('HOT_WATER',  'BPC2',    'Bomba BPC2',                    'Sala de calderas'),
        ('HOT_WATER',  'BPC3',    'Bomba BPC3',                    'Sala de calderas'),
        ('SOLAR',      'PS',      'Paneles solares',               'Azotea'),
        ('SOLAR',      'T1',      'Tanque T1',                     'Azotea'),
        ('SOLAR',      'T2',      'Tanque T2',                     'Azotea'),
        ('SOLAR',      'BR1',     'Bomba de recirculación BR1',    'Azotea'),
        ('SOLAR',      'BR2',     'Bomba de recirculación BR2',    'Azotea'),
        ('SOLAR',      'BR3',     'Bomba de recirculación BR3',    'Azotea'),
        ('SOLAR',      'BIS1',    'Bomba BIS1',                    'Azotea'),
        ('SOLAR',      'BST1',    'Bomba BST1',                    'Azotea'),
        ('SOLAR',      'BPS1',    'Bomba BPS1',                    'Azotea'),
        ('SOLAR',      'BPR1',    'Bomba BPR1',                    'Azotea'),
        ('SOLAR',      'BPR2',    'Bomba BPR2',                    'Azotea'),
        ('POOL',       'C3',      'Caldera C3 (piscina)',          'Piscina'),
        ('POOL',       'IS',      'Intercambiador piscina solar',  'Piscina'),
        ('POOL',       'IC',      'Intercambiador caldera',        'Piscina')
    ) AS e(system, code, name, sector)
    ON CONFLICT DO NOTHING;

    -- Check list diario: estado ON/OFF de cada equipo, mañana y noche.
    INSERT INTO control_templates (hotel_id, type, name, expected_shifts)
    VALUES (p_hotel, 'DAILY_CHECKLIST', 'Check list diario', ARRAY['MORNING', 'NIGHT'])
    ON CONFLICT DO NOTHING;
    SELECT id INTO v_check FROM control_templates
    WHERE hotel_id = p_hotel AND type = 'DAILY_CHECKLIST' AND lower(name) = 'check list diario';

    FOR r IN SELECT * FROM (VALUES
        ('Tablero y generador', 'TG',     'Tablero general'),
        ('Tablero y generador', 'GEN',    'Generador'),
        ('Bombas',              'B-PRES', 'Presurización'),
        ('Bombas',              'B-ELEV', 'Elevadoras'),
        ('Bombas',              'B-CLOA', 'Cloacal'),
        ('Bombas',              'B-DESA', 'Desagote'),
        ('Sistema de incendio', 'INC-J',  'Bomba jockey'),
        ('Sistema de incendio', 'INC-P',  'Bomba principal'),
        ('HVAC',                'AA',     'Aire acondicionado'),
        ('HVAC',                'INY',    'Inyección'),
        ('HVAC',                'EXT',    'Extracción')
    ) AS x(section, code, label) LOOP
        i := i + 1;
        PERFORM sigema_add_control_item(p_hotel, v_check, 'state:' || r.code, r.section, r.code, r.label,
                                        'STATE', 'ON_OFF', NULL, NULL, NULL, i);
    END LOOP;

    -- Rutina de agua caliente (SAC) en 3 pasos: Principal, Solar, Piscina.
    INSERT INTO control_templates (hotel_id, type, name, expected_shifts)
    VALUES (p_hotel, 'HOT_WATER_ROUTINE', 'Rutina agua caliente (SAC)', ARRAY['MORNING'])
    ON CONFLICT DO NOTHING;
    SELECT id INTO v_sac FROM control_templates
    WHERE hotel_id = p_hotel AND type = 'HOT_WATER_ROUTINE' AND lower(name) = 'rutina agua caliente (sac)';

    i := 0;
    FOR r IN SELECT * FROM (VALUES
        -- section,    key,           equipo, label,                         kind,     estados,      unidad, min,  max
        ('Principal', 'status:C1',   'C1',   'Caldera C1 · estado',          'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Principal', 'temp:C1',     'C1',   'Caldera C1 · temperatura',     'NUMBER', NULL,         '°C',   55,   65),
        ('Principal', 'status:C2',   'C2',   'Caldera C2 · estado',          'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Principal', 'temp:C2',     'C2',   'Caldera C2 · temperatura',     'NUMBER', NULL,         '°C',   55,   65),
        ('Principal', 'temp:T3',     'T3',   'Tanque T3',                    'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Principal', 'temp:T4',     'T4',   'Tanque T4',                    'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Principal', 'status:BC',   'BC',   'Bomba de calor · estado',      'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Principal', 'temp:BC1',    'BC',   'Bomba de calor BC1',           'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Principal', 'temp:BC2',    'BC',   'Bomba de calor BC2',           'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Principal', 'temp:ACS',    'ACS',  'Salida ACS',                   'NUMBER', NULL,         '°C',   50,   60),
        ('Principal', 'status:OSE',  'OSE',  'Conexión OSE',                 'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Principal', 'pump:BSC1',   'BSC1', 'Bomba BSC1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Principal', 'pump:BSC2',   'BSC2', 'Bomba BSC2',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Principal', 'pump:BSC3',   'BSC3', 'Bomba BSC3',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Principal', 'pump:BPC1',   'BPC1', 'Bomba BPC1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Principal', 'pump:BPC2',   'BPC2', 'Bomba BPC2',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Principal', 'pump:BPC3',   'BPC3', 'Bomba BPC3',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'status:PS',   'PS',   'Paneles solares · estado',     'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Solar',     'temp:PS',     'PS',   'Temperatura de paneles',       'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'temp:T1',     'T1',   'Tanque T1',                    'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'temp:T2',     'T2',   'Tanque T2',                    'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'temp:BR1',    'BR1',  'Bomba BR1 · temperatura',      'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'pump:BR1',    'BR1',  'Bomba BR1',                    'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'temp:BR2',    'BR2',  'Bomba BR2 · temperatura',      'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'pump:BR2',    'BR2',  'Bomba BR2',                    'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'temp:BR3',    'BR3',  'Bomba BR3 · temperatura',      'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Solar',     'pump:BR3',    'BR3',  'Bomba BR3',                    'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'pump:BIS1',   'BIS1', 'Bomba BIS1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'pump:BST1',   'BST1', 'Bomba BST1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'pump:BPS1',   'BPS1', 'Bomba BPS1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'pump:BPR1',   'BPR1', 'Bomba BPR1',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Solar',     'pump:BPR2',   'BPR2', 'Bomba BPR2',                   'STATE',  'ON_OFF',     NULL,   NULL, NULL),
        ('Piscina',   'status:C3',   'C3',   'Caldera C3 · estado',          'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Piscina',   'temp:C3',     'C3',   'Caldera C3 · temperatura',     'NUMBER', NULL,         '°C',   NULL, NULL),
        ('Piscina',   'status:IS',   'IS',   'Intercambiador solar',         'STATE',  'IN_SERVICE', NULL,   NULL, NULL),
        ('Piscina',   'status:IC',   'IC',   'Intercambiador caldera',       'STATE',  'IN_SERVICE', NULL,   NULL, NULL)
    ) AS x(section, key, code, label, kind, opts, unit, mn, mx) LOOP
        i := i + 1;
        PERFORM sigema_add_control_item(p_hotel, v_sac, r.key, r.section, r.code, r.label,
                                        r.kind, r.opts, r.unit, r.mn, r.mx, i);
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
    PERFORM sigema_seed_hotel_controls(p_hotel);
END;
$$;
-- +goose StatementEnd

SELECT sigema_seed_hotel_controls(id) FROM hotels;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sigema_provision_hotel(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sigema_seed_hotel_catalogs(p_hotel);
END;
$$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS sigema_seed_hotel_controls(UUID);
DROP FUNCTION IF EXISTS sigema_add_control_item(UUID, UUID, TEXT, TEXT, TEXT, TEXT, TEXT, TEXT, TEXT, NUMERIC, NUMERIC, INT);
DROP TABLE IF EXISTS control_values;
DROP TABLE IF EXISTS control_runs;
DROP TABLE IF EXISTS control_template_items;
DROP TABLE IF EXISTS control_templates;
DROP TABLE IF EXISTS equipment;
