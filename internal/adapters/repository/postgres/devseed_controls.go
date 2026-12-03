package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

func init() { devSeedSteps = append(devSeedSteps, seedControlRuns) }

// seedControlRuns carga un check list de hoy en el hotel demo-centro, con el
// generador apagado (para ver la alerta en Inicio).
func seedControlRuns(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		WITH t AS (
			SELECT id, version FROM control_templates
			WHERE hotel_id = $1 AND type = 'DAILY_CHECKLIST' AND active ORDER BY created_at LIMIT 1
		), r AS (
			INSERT INTO control_runs (id, hotel_id, template_id, template_version, operator_id, shift, performed_at, local_date)
			SELECT $2, $1, t.id, t.version, 'usr-tecnico', 'MORNING', now() - interval '1 hour',
			       (now() AT TIME ZONE 'America/Montevideo')::date
			FROM t
			ON CONFLICT (id) DO NOTHING
			RETURNING id, template_id
		)
		INSERT INTO control_values (run_id, hotel_id, item_id, state)
		SELECT r.id, $1, i.id, CASE WHEN i.key = 'state:GEN' THEN 'OFF' ELSE 'ON' END
		FROM r JOIN control_template_items i ON i.template_id = r.template_id
		WHERE i.kind = 'STATE' AND i.state_options = 'ON_OFF' AND i.active`,
		"11111111-1111-4111-8111-111111111111", "c0000000-0000-4000-8000-000000000001")
	if err != nil {
		return fmt.Errorf("seed controles: %w", err)
	}
	return nil
}
