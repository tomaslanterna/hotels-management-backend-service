package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
)

func init() { devSeedSteps = append(devSeedSteps, seedKenfix) }

// Ids determinísticos: correr el seed dos veces no duplica nada.
var kenfixSeedNS = uuid.MustParse("0b8a9f8e-2f43-4c7e-9a51-6d3c3e1d5a10")

func kenfixSeedID(parts ...string) string {
	key := ""
	for _, p := range parts {
		key += p + "|"
	}
	return uuid.NewSHA1(kenfixSeedNS, []byte(key)).String()
}

type kenfixSeedHotel struct {
	id, admin, tech  string
	floors, perFloor int
}

// seedKenfix carga un catálogo de ejemplo en los dos hoteles demo: números de
// habitación genéricos, frecuencias mezcladas, revisiones de los últimos meses
// y bloqueos abiertos y cerrados (uno se bloquea hoy). Nada de un hotel real.
func seedKenfix(ctx context.Context, tx *sql.Tx) error {
	loc, err := time.LoadLocation("America/Montevideo")
	if err != nil {
		loc = time.UTC
	}
	today := domain.DateOf(time.Now().In(loc))
	hotels := []kenfixSeedHotel{
		{"11111111-1111-4111-8111-111111111111", "usr-admin", "usr-tecnico", 4, 10},
		{"22222222-2222-4222-8222-222222222222", "usr-admin-playa", "usr-tecnico-playa", 2, 10},
	}
	checklist, _ := json.Marshal(func() []domain.KenfixCheck {
		out := make([]domain.KenfixCheck, len(domain.DefaultKenfixChecklist))
		for i, it := range domain.DefaultKenfixChecklist {
			out[i] = domain.KenfixCheck{Item: it, Result: "OK"}
		}
		return out
	}())
	for _, h := range hotels {
		if err := ensureSettings(ctx, tx, h.id); err != nil {
			return fmt.Errorf("seed Ken-Fix: %w", err)
		}
		roomIDs := map[int]string{}
		for f := 1; f <= h.floors; f++ {
			for i := 1; i <= h.perFloor; i++ {
				n := f*100 + i
				freq := 1
				switch i % 5 {
				case 1:
					freq = 3
				case 3:
					freq = 2
				}
				id := kenfixSeedID(h.id, "room", strconv.Itoa(n))
				roomIDs[n] = id
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO kenfix_rooms (id, hotel_id, number, frequency, out_of_service, usage_nights)
					VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
					id, h.id, n, freq, n == f*100+h.perFloor && f == h.floors, (n*37)%300); err != nil {
					return fmt.Errorf("seed habitaciones Ken-Fix: %w", err)
				}
			}
		}
		// Revisiones OK repartidas en los últimos meses. Las terminadas en 0 nunca se revisaron.
		for n, roomID := range roomIDs {
			if n%10 == 0 {
				continue
			}
			ago := (n*13)%170 + 1
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO kenfix_reviews (id, hotel_id, room_id, review_date, status, checklist, created_by, created_at)
				VALUES ($1, $2, $3, $4::date, 'OK', $5, $6, now() - make_interval(days => $7))
				ON CONFLICT (id) DO NOTHING`,
				kenfixSeedID(h.id, "rev", strconv.Itoa(n)), h.id, roomID, string(today.AddDays(-ago)), checklist, h.tech, ago); err != nil {
				return fmt.Errorf("seed revisiones Ken-Fix: %w", err)
			}
		}
		blocks := []struct {
			room       int
			status     string
			priority   string
			ago        int
			blockDate  *domain.Date
			details    string
			blockState string
		}{
			{h.floors*100 + 2, "BLOCK_PENDING", "ALTA", 3, &today, "Pierde la descarga del inodoro", "OPEN"},
			{h.floors*100 + 4, "BLOCK_IMMEDIATE", "MEDIA", 1, nil, "Sin agua caliente en la ducha", "OPEN"},
			{h.floors*100 + 6, "BLOCK_PENDING", "BAJA", 12, nil, "Junta de la mampara despegada", "OPEN"},
			{108, "BLOCK_PENDING", "MEDIA", 20, nil, "Humedad en el placard", "DONE"},
		}
		for _, b := range blocks {
			roomID, ok := roomIDs[b.room]
			if !ok {
				continue
			}
			revID := kenfixSeedID(h.id, "block-rev", strconv.Itoa(b.room))
			problem, _ := json.Marshal([]domain.KenfixCheck{{Item: domain.DefaultKenfixChecklist[0], Result: "PROBLEM"}})
			var blockDate any
			if b.blockDate != nil {
				blockDate = string(*b.blockDate)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO kenfix_reviews (id, hotel_id, room_id, review_date, status, block_priority, block_date, details, checklist, created_by, created_at)
				VALUES ($1, $2, $3, $4::date, $5, $6, $7::date, $8, $9, $10, now() - make_interval(days => $11))
				ON CONFLICT (id) DO NOTHING`,
				revID, h.id, roomID, string(today.AddDays(-b.ago)), b.status, b.priority, blockDate, b.details, problem, h.tech, b.ago); err != nil {
				return fmt.Errorf("seed revisiones con bloqueo Ken-Fix: %w", err)
			}
			var closedAt, closedBy any
			if b.blockState != "OPEN" {
				closedAt, closedBy = time.Now().Add(-5*24*time.Hour), h.tech
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO kenfix_blocks (id, hotel_id, room_id, origin_review_id, immediate, priority, details, detected_on, block_date,
				                           status, closed_at, closed_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9::date, $10, $11, $12)
				ON CONFLICT DO NOTHING`,
				kenfixSeedID(h.id, "block", strconv.Itoa(b.room)), h.id, roomID, revID, b.status == "BLOCK_IMMEDIATE", b.priority,
				b.details, string(today.AddDays(-b.ago)), blockDate, b.blockState, closedAt, closedBy); err != nil {
				return fmt.Errorf("seed bloqueos Ken-Fix: %w", err)
			}
		}
	}
	return nil
}
