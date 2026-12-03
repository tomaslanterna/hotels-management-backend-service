-- Rutina de la piscina (planilla «Rutina - PISCINA PRINCIPAL»): agua (pH,
-- cloro, temperatura, sal), equipos (Bien / Falla), válvulas (Abierta /
-- Cerrada) y ajustes de producto. Es de expansión: amplía los CHECK y agrega
-- datos, así que se aplica antes del deploy.

-- +goose Up
ALTER TABLE control_templates DROP CONSTRAINT control_templates_type_check;
ALTER TABLE control_templates ADD CONSTRAINT control_templates_type_check
    CHECK (type IN ('DAILY_CHECKLIST', 'HOT_WATER_ROUTINE', 'POOL_ROUTINE'));

ALTER TABLE control_template_items DROP CONSTRAINT control_template_items_state_options_check;
ALTER TABLE control_template_items ADD CONSTRAINT control_template_items_state_options_check
    CHECK (state_options IN ('ON_OFF', 'IN_SERVICE', 'OK_FAIL', 'OPEN_CLOSED'));

ALTER TABLE control_values DROP CONSTRAINT control_values_state_check;
ALTER TABLE control_values ADD CONSTRAINT control_values_state_check
    CHECK (state IN ('ON', 'OFF', 'IN_SERVICE', 'OUT_OF_SERVICE', 'OK', 'FAIL', 'OPEN', 'CLOSED'));

-- Equipos y plantilla de la piscina. Idempotente. La caldera C3 ya existe
-- (sigema_seed_hotel_controls).
-- +goose StatementBegin
CREATE FUNCTION sigema_seed_hotel_pool(p_hotel UUID) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    v_pool UUID;
    r      RECORD;
    i      INT := 0;
BEGIN
    INSERT INTO equipment (hotel_id, system, code, name, sector_id)
    SELECT p_hotel, 'POOL', e.code, e.name,
           (SELECT id FROM sectors s WHERE s.hotel_id = p_hotel AND lower(s.name) = 'piscina')
    FROM (VALUES
        ('FILTRO', 'Filtro (piscina)'),
        ('BOMBA',  'Bomba (piscina)'),
        ('TE',     'Tablero eléctrico (piscina)'),
        ('CLOR',   'Clorador (piscina)')
    ) AS e(code, name)
    ON CONFLICT DO NOTHING;

    -- Un control a la mañana y otro a la tarde/noche.
    INSERT INTO control_templates (hotel_id, type, name, expected_shifts)
    VALUES (p_hotel, 'POOL_ROUTINE', 'Rutina piscina', ARRAY['MORNING', 'NIGHT'])
    ON CONFLICT DO NOTHING;
    SELECT id INTO v_pool FROM control_templates
    WHERE hotel_id = p_hotel AND type = 'POOL_ROUTINE' AND lower(name) = 'rutina piscina';

    -- Los rangos son provisorios: se editan desde Estándares.
    FOR r IN SELECT * FROM (VALUES
        -- section,   key,             equipo,   label,               kind,     estados,       unidad, min,  max
        ('Agua',      'num:ph',        NULL,     'pH',                'NUMBER', NULL,          NULL,   7.2,  7.6),
        ('Agua',      'num:cl',        NULL,     'Cloro',             'NUMBER', NULL,          'ppm',  NULL, NULL),
        ('Agua',      'num:temp',      NULL,     'Temperatura',       'NUMBER', NULL,          '°C',   NULL, NULL),
        ('Agua',      'num:salt',      NULL,     'Sal',               'NUMBER', NULL,          'ppm',  NULL, NULL),
        ('Equipos',   'state:FILTRO',  'FILTRO', 'Filtro',            'STATE',  'OK_FAIL',     NULL,   NULL, NULL),
        ('Equipos',   'state:BOMBA',   'BOMBA',  'Bomba',             'STATE',  'OK_FAIL',     NULL,   NULL, NULL),
        ('Equipos',   'state:TE',      'TE',     'Tablero eléctrico', 'STATE',  'OK_FAIL',     NULL,   NULL, NULL),
        ('Equipos',   'state:CLOR',    'CLOR',   'Clorador',          'STATE',  'OK_FAIL',     NULL,   NULL, NULL),
        ('Equipos',   'state:C3',      'C3',     'Caldera',           'STATE',  'IN_SERVICE',  NULL,   NULL, NULL),
        ('Válvulas',  'state:V-SKIM',  NULL,     'Skimmer',           'STATE',  'OPEN_CLOSED', NULL,   NULL, NULL),
        ('Válvulas',  'state:V-ASP',   NULL,     'Aspiración',        'STATE',  'OPEN_CLOSED', NULL,   NULL, NULL),
        ('Válvulas',  'state:V-FONDO', NULL,     'Fondo',             'STATE',  'OPEN_CLOSED', NULL,   NULL, NULL),
        ('Ajustes',   'num:salt_add',  NULL,     'Sal agregada',      'NUMBER', NULL,          'kg',   NULL, NULL),
        ('Ajustes',   'num:ph_add',    NULL,     'Corrector de pH',   'NUMBER', NULL,          'L',    NULL, NULL)
    ) AS x(section, key, code, label, kind, opts, unit, mn, mx) LOOP
        i := i + 1;
        PERFORM sigema_add_control_item(p_hotel, v_pool, r.key, r.section, r.code, r.label,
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
    PERFORM sigema_seed_hotel_meters(p_hotel);
    PERFORM sigema_seed_hotel_pool(p_hotel);
END;
$$;
-- +goose StatementEnd

SELECT sigema_seed_hotel_pool(id) FROM hotels;

-- +goose Down
-- Borra todo lo de la piscina (controles cargados incluidos) para poder volver
-- a los CHECK anteriores.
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
DROP FUNCTION IF EXISTS sigema_seed_hotel_pool(UUID);

DELETE FROM attachments a USING control_runs r, control_templates t
WHERE a.owner_type = 'CONTROL_RUN' AND a.owner_id = r.id::text
  AND r.template_id = t.id AND t.type = 'POOL_ROUTINE';
DELETE FROM control_runs r USING control_templates t
WHERE r.template_id = t.id AND t.type = 'POOL_ROUTINE';  -- control_values cae en cascada
DELETE FROM control_templates WHERE type = 'POOL_ROUTINE';  -- los ítems caen en cascada
DELETE FROM equipment e
WHERE e.system = 'POOL' AND e.code IN ('FILTRO', 'BOMBA', 'TE', 'CLOR')
  AND NOT EXISTS (SELECT 1 FROM control_template_items i WHERE i.equipment_id = e.id);

ALTER TABLE control_values DROP CONSTRAINT control_values_state_check;
ALTER TABLE control_values ADD CONSTRAINT control_values_state_check
    CHECK (state IN ('ON', 'OFF', 'IN_SERVICE', 'OUT_OF_SERVICE'));

ALTER TABLE control_template_items DROP CONSTRAINT control_template_items_state_options_check;
ALTER TABLE control_template_items ADD CONSTRAINT control_template_items_state_options_check
    CHECK (state_options IN ('ON_OFF', 'IN_SERVICE'));

ALTER TABLE control_templates DROP CONSTRAINT control_templates_type_check;
ALTER TABLE control_templates ADD CONSTRAINT control_templates_type_check
    CHECK (type IN ('DAILY_CHECKLIST', 'HOT_WATER_ROUTINE'));
