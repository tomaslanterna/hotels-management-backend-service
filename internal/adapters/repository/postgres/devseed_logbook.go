package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

func init() { devSeedSteps = append(devSeedSteps, seedLogbook) }

// seedLogbook carga dos novedades en demo-centro (una pendiente).
func seedLogbook(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO logbook_entries (id, hotel_id, sector_id, place_detail, body, occurred_at, local_date, start_time, end_time, author_id, pending, pending_note)
		SELECT v.id::uuid, $1, (SELECT id FROM sectors WHERE hotel_id = $1 AND name = v.sector), v.place, v.body,
		       now() - v.ago, ((now() - v.ago) AT TIME ZONE 'America/Montevideo')::date, v.st::time, v.et::time,
		       'usr-tecnico', v.pending, v.note
		FROM (VALUES
			('d0000000-0000-4000-8000-000000000001', 'Piscina', 'Sala de máquinas', 'Se cambió la bomba de recirculación BR2', interval '3 hours', '07:30', '09:00', true, 'Falta purgar el circuito'),
			('d0000000-0000-4000-8000-000000000002', 'Generador', NULL, 'Prueba semanal del generador sin novedades', interval '1 day', '10:00', '10:20', false, NULL)
		) AS v(id, sector, place, body, ago, st, et, pending, note)
		ON CONFLICT (id) DO NOTHING`, "11111111-1111-4111-8111-111111111111")
	if err != nil {
		return fmt.Errorf("seed novedades: %w", err)
	}
	return nil
}
