package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

func init() { devSeedSteps = append(devSeedSteps, seedConsumption) }

// seedConsumption carga las lecturas de gas y agua de los últimos 7 días en demo-centro.
func seedConsumption(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		WITH days AS (
			SELECT g AS n, ((now() AT TIME ZONE 'America/Montevideo')::date - g) AS d
			FROM generate_series(1, 7) AS g
		), ins AS (
			INSERT INTO consumption_readings (id, hotel_id, local_date, occupied_rooms, recorded_by, recorded_at)
			SELECT md5('sigema-seed-consumo-' || d)::uuid, $1, d, 55 + (n * 7) % 30, 'usr-tecnico',
			       (d + time '08:00') AT TIME ZONE 'America/Montevideo'
			FROM days
			ON CONFLICT DO NOTHING
			RETURNING id, local_date
		)
		INSERT INTO meter_readings (reading_id, hotel_id, meter_id, value)
		SELECT ins.id, $1, m.id,
		       CASE m.kind WHEN 'GAS' THEN 12000 + (7 - days.n) * 85.5 ELSE 4300 + (7 - days.n) * 42 END
		FROM ins
		JOIN days ON days.d = ins.local_date
		JOIN meters m ON m.hotel_id = $1 AND m.active`,
		"11111111-1111-4111-8111-111111111111")
	if err != nil {
		return fmt.Errorf("seed consumos: %w", err)
	}
	return nil
}
