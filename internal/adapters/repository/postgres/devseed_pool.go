package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

func init() { devSeedSteps = append(devSeedSteps, seedPoolRuns) }

// poolSheetRow es una fila de la planilla «Rutina - PISCINA PRINCIPAL».
type poolSheetRow struct {
	at, operator, shift string // hora local del hotel
	cl, ph              float64
	temp                *float64
	notes               string
}

// seedPoolRuns carga como historial los controles de la planilla de la
// piscina (20/11 al 1/12) en el hotel demo-centro. En todos, los equipos están
// en Bien, la caldera fuera de servicio, el skimmer y el fondo abiertos y la
// aspiración cerrada.
func seedPoolRuns(ctx context.Context, tx *sql.Tx) error {
	const hotel = "11111111-1111-4111-8111-111111111111"
	t := func(v float64) *float64 { return &v }
	rows := []poolSheetRow{
		{"2026-11-20 19:30", "usr-npintos", "NIGHT", 5.0, 7.2, t(26.4), ""},
		{"2026-11-21 08:40", "usr-alvaro", "MORNING", 5.0, 7.2, t(24.7), "Se limpia el filtro."},
		{"2026-11-21 19:30", "usr-npintos", "NIGHT", 5.0, 7.2, t(27.2), ""},
		{"2026-11-22 08:40", "usr-alvaro", "MORNING", 5.0, 7.2, t(25.5), ""},
		{"2026-11-22 19:30", "usr-npintos", "NIGHT", 5.0, 6.8, t(27.9), ""},
		{"2026-11-23 08:40", "usr-alvaro", "MORNING", 3.0, 7.2, t(27.4), ""},
		{"2026-11-24 07:30", "usr-emiliano", "MORNING", 3.0, 7.2, nil, ""},
		{"2026-11-24 08:40", "usr-alvaro", "MORNING", 3.0, 6.8, t(28.5), ""},
		{"2026-11-25 08:40", "usr-alvaro", "MORNING", 3.0, 7.8, t(26.3), ""},
		{"2026-11-25 19:30", "usr-npintos", "NIGHT", 3.0, 7.2, t(28.4), ""},
		{"2026-11-26 08:40", "usr-alvaro", "MORNING", 5.0, 7.8, t(25.8), ""},
		{"2026-11-26 19:30", "usr-npintos", "NIGHT", 3.0, 7.2, t(28.1), ""},
		{"2026-11-27 19:30", "usr-npintos", "NIGHT", 3.0, 6.8, t(28.4), ""},
		{"2026-11-28 19:30", "usr-npintos", "NIGHT", 3.0, 6.8, t(29.8), ""},
		{"2026-11-29 08:40", "usr-alvaro", "MORNING", 5.0, 7.2, t(27.3), ""},
		{"2026-11-29 19:30", "usr-npintos", "NIGHT", 5.0, 7.2, t(30.8), ""},
		{"2026-11-30 08:40", "usr-alvaro", "MORNING", 5.0, 7.2, t(28.0), ""},
		{"2026-11-30 19:30", "usr-npintos", "NIGHT", 3.0, 7.2, t(31.2), ""},
		{"2026-12-01 08:40", "usr-emiliano", "MORNING", 3.0, 7.2, nil, ""},
	}
	var tpl string
	var version int
	if err := tx.QueryRowContext(ctx, `
		SELECT id, version FROM control_templates
		WHERE hotel_id = $1 AND type = 'POOL_ROUTINE' AND active ORDER BY created_at LIMIT 1`, hotel).Scan(&tpl, &version); err != nil {
		return fmt.Errorf("seed piscina: plantilla: %w", err)
	}
	for i, r := range rows {
		id := fmt.Sprintf("d0000000-0000-4000-8000-%012d", i+1)
		var notes any
		if r.notes != "" {
			notes = r.notes
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO control_runs (id, hotel_id, template_id, template_version, operator_id, shift, performed_at, local_date, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7::timestamp AT TIME ZONE 'America/Montevideo', $7::timestamp::date, $8)
			ON CONFLICT (id) DO NOTHING`,
			id, hotel, tpl, version, r.operator, r.shift, r.at, notes); err != nil {
			return fmt.Errorf("seed piscina %s: %w", r.at, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO control_values (run_id, hotel_id, item_id, state, number, normal_min, normal_max, out_of_range)
			SELECT $1, $2, i.id, v.state, v.number, i.normal_min, i.normal_max,
			       COALESCE(v.number < i.normal_min OR v.number > i.normal_max, false)
			FROM control_template_items i
			JOIN (VALUES
				('num:ph',        NULL::text,       $4::numeric),
				('num:cl',        NULL,             $5::numeric),
				('num:temp',      NULL,             $6::numeric),
				('state:FILTRO',  'OK',             NULL),
				('state:BOMBA',   'OK',             NULL),
				('state:TE',      'OK',             NULL),
				('state:CLOR',    'OK',             NULL),
				('state:C3',      'OUT_OF_SERVICE', NULL),
				('state:V-SKIM',  'OPEN',           NULL),
				('state:V-ASP',   'CLOSED',         NULL),
				('state:V-FONDO', 'OPEN',           NULL)
			) AS v(key, state, number) ON v.key = i.key
			WHERE i.hotel_id = $2 AND i.template_id = $3 AND (v.state IS NOT NULL OR v.number IS NOT NULL)
			ON CONFLICT DO NOTHING`,
			id, hotel, tpl, r.ph, r.cl, r.temp); err != nil {
			return fmt.Errorf("seed piscina %s: valores: %w", r.at, err)
		}
	}
	return nil
}
