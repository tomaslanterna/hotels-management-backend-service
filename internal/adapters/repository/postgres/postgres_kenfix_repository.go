package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

const (
	errKenfixReviewNotFound = "revisión no encontrada"
	errKenfixBlockNotFound  = "bloqueo no encontrado"
	errKenfixRoomNotFound   = "la habitación no está en el catálogo de Ken-Fix"
)

type kenfixRepository struct {
	db *sql.DB
}

func NewKenfixRepository(db *sql.DB) ports.KenfixRepository {
	return &kenfixRepository{db: db}
}

// ── Configuración ───────────────────────────────────────────────────────────

// ensureSettings crea la configuración por defecto si el hotel no la tiene
// (los hoteles nuevos la reciben con sigema_provision_hotel).
func ensureSettings(ctx context.Context, q queryer, hotelID string) error {
	items, _ := json.Marshal(domain.DefaultKenfixChecklist)
	_, err := q.ExecContext(ctx, `INSERT INTO kenfix_settings (hotel_id, checklist_items) VALUES ($1, $2) ON CONFLICT (hotel_id) DO NOTHING`,
		hotelID, items)
	return wrap(mapErr(err, "hotel no encontrado"), "creando la configuración de Ken-Fix")
}

func (r *kenfixRepository) Settings(ctx context.Context, hotelID string) (domain.KenfixSettings, error) {
	s := domain.DefaultKenfixSettings()
	var items []byte
	var export, updated sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT cycle_months, alert_days, min_days_between_reviews, to_char(arrival_cutoff, 'HH24:MI'),
		       to_char(block_release_time, 'HH24:MI'), stale_unscheduled_days, checklist_items, last_block_export_at, updated_at
		FROM kenfix_settings WHERE hotel_id = $1`, hotelID).Scan(&s.CycleMonths, &s.AlertDays, &s.MinDaysBetweenReviews,
		&s.ArrivalCutoff, &s.BlockReleaseTime, &s.StaleUnscheduledDays, &items, &export, &updated)
	if err == sql.ErrNoRows {
		return domain.DefaultKenfixSettings(), nil
	}
	if err != nil {
		return s, wrap(err, "leyendo la configuración de Ken-Fix")
	}
	if err := json.Unmarshal(items, &s.ChecklistItems); err != nil {
		return s, wrap(err, "leyendo el checklist de Ken-Fix")
	}
	if export.Valid {
		s.LastBlockExportAt = &export.Time
	}
	if updated.Valid {
		s.UpdatedAt = &updated.Time
	}
	return s, nil
}

func (r *kenfixRepository) SaveSettings(ctx context.Context, hotelID string, s domain.KenfixSettings, userID string, at time.Time) error {
	items, err := json.Marshal(s.ChecklistItems)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO kenfix_settings (hotel_id, cycle_months, alert_days, min_days_between_reviews, arrival_cutoff,
		                             block_release_time, stale_unscheduled_days, checklist_items, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5::time, $6::time, $7, $8, $9, $10)
		ON CONFLICT (hotel_id) DO UPDATE SET
			cycle_months = EXCLUDED.cycle_months, alert_days = EXCLUDED.alert_days,
			min_days_between_reviews = EXCLUDED.min_days_between_reviews, arrival_cutoff = EXCLUDED.arrival_cutoff,
			block_release_time = EXCLUDED.block_release_time, stale_unscheduled_days = EXCLUDED.stale_unscheduled_days,
			checklist_items = EXCLUDED.checklist_items, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by`,
		hotelID, s.CycleMonths, s.AlertDays, s.MinDaysBetweenReviews, s.ArrivalCutoff, s.BlockReleaseTime,
		s.StaleUnscheduledDays, items, at, userID)
	return wrap(mapErr(err, "hotel no encontrado"), "guardando la configuración de Ken-Fix")
}

func (r *kenfixRepository) MarkBlockExport(ctx context.Context, hotelID string, at time.Time) (*time.Time, error) {
	var prev *time.Time
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		if err := ensureSettings(ctx, tx, hotelID); err != nil {
			return err
		}
		var p sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT last_block_export_at FROM kenfix_settings WHERE hotel_id = $1 FOR UPDATE`, hotelID).Scan(&p); err != nil {
			return err
		}
		if p.Valid {
			prev = &p.Time
		}
		_, err := tx.ExecContext(ctx, `UPDATE kenfix_settings SET last_block_export_at = $2 WHERE hotel_id = $1`, hotelID, at)
		return err
	})
	return prev, wrap(err, "anotando el PDF de bloqueos")
}

func (r *kenfixRepository) ClaimDailyPush(ctx context.Context, hotelID string, day domain.Date) (bool, error) {
	if err := ensureSettings(ctx, r.db, hotelID); err != nil {
		return false, err
	}
	res, err := r.db.ExecContext(ctx, `UPDATE kenfix_settings SET last_daily_push_on = $2::date
		WHERE hotel_id = $1 AND (last_daily_push_on IS NULL OR last_daily_push_on < $2::date)`, hotelID, string(day))
	if err != nil {
		return false, wrap(err, "anotando el aviso diario de Ken-Fix")
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ── Habitaciones ────────────────────────────────────────────────────────────

func scanRoom(sc scanner) (*domain.KenfixRoom, error) {
	var k domain.KenfixRoom
	var usage sql.NullInt64
	var notes sql.NullString
	if err := sc.Scan(&k.ID, &k.Number, &k.Frequency, &k.OutOfService, &usage, &notes); err != nil {
		return nil, err
	}
	if usage.Valid {
		v := int(usage.Int64)
		k.UsageNights = &v
	}
	k.Notes = strPtr(notes)
	return &k, nil
}

const roomCols = `id, number, frequency, out_of_service, usage_nights, notes`

func (r *kenfixRepository) Rooms(ctx context.Context, hotelID string) ([]domain.KenfixRoom, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+roomCols+` FROM kenfix_rooms WHERE hotel_id = $1 ORDER BY number LIMIT 5000`, hotelID)
	if err != nil {
		return nil, wrap(err, "listando habitaciones de Ken-Fix")
	}
	defer rows.Close()
	out := []domain.KenfixRoom{}
	for rows.Next() {
		k, err := scanRoom(rows)
		if err != nil {
			return nil, wrap(err, "leyendo habitaciones de Ken-Fix")
		}
		out = append(out, *k)
	}
	return out, wrap(rows.Err(), "leyendo habitaciones de Ken-Fix")
}

func (r *kenfixRepository) AddRooms(ctx context.Context, hotelID string, numbers []int) (int, error) {
	if len(numbers) == 0 {
		return 0, nil
	}
	res, err := r.db.ExecContext(ctx, `INSERT INTO kenfix_rooms (hotel_id, number)
		SELECT $1, n FROM unnest($2::int[]) AS n ON CONFLICT (hotel_id, number) DO NOTHING`, hotelID, pq.Array(numbers))
	if err != nil {
		return 0, wrap(mapErr(err, "hotel no encontrado"), "agregando habitaciones")
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (r *kenfixRepository) UpdateRoom(ctx context.Context, hotelID string, number int, p domain.KenfixRoomPatch) (*domain.KenfixRoom, error) {
	var b setBuilder
	if p.Frequency != nil {
		b.add("frequency", *p.Frequency)
	}
	if p.OutOfService != nil {
		b.add("out_of_service", *p.OutOfService)
	}
	if p.Notes.Set {
		b.add("notes", nullStr(p.Notes.Value))
	}
	b.sets = append(b.sets, "updated_at = now()")
	k, err := scanRoom(r.db.QueryRowContext(ctx, `UPDATE kenfix_rooms SET `+strings.Join(b.sets, ", ")+
		` WHERE hotel_id = `+b.arg(hotelID)+` AND number = `+b.arg(number)+` RETURNING `+roomCols, b.args...))
	return k, wrap(mapErr(err, errKenfixRoomNotFound), "editando habitación")
}

func (r *kenfixRepository) SetFrequencies(ctx context.Context, hotelID string, byNumber map[int]int) error {
	groups := map[int][]int{}
	all := []int{}
	for n, f := range byNumber {
		groups[f] = append(groups[f], n)
		all = append(all, n)
	}
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE kenfix_rooms SET frequency = 1, updated_at = now()
			WHERE hotel_id = $1 AND frequency <> 1 AND NOT (number = ANY($2::int[]))`, hotelID, pq.Array(all)); err != nil {
			return err
		}
		for f, nums := range groups {
			if _, err := tx.ExecContext(ctx, `UPDATE kenfix_rooms SET frequency = $3, updated_at = now()
				WHERE hotel_id = $1 AND number = ANY($2::int[]) AND frequency <> $3`, hotelID, pq.Array(nums), f); err != nil {
				return err
			}
		}
		return nil
	})
	return wrap(mapErr(err, errKenfixRoomNotFound), "guardando frecuencias")
}

func (r *kenfixRepository) SetUsage(ctx context.Context, hotelID string, byNumber map[int]int) error {
	if len(byNumber) == 0 {
		return nil
	}
	nums, nights := make([]int, 0, len(byNumber)), make([]int, 0, len(byNumber))
	for n, v := range byNumber {
		nums, nights = append(nums, n), append(nights, v)
	}
	_, err := r.db.ExecContext(ctx, `UPDATE kenfix_rooms k SET usage_nights = v.nights, updated_at = now()
		FROM unnest($2::int[], $3::int[]) AS v(num, nights)
		WHERE k.hotel_id = $1 AND k.number = v.num`, hotelID, pq.Array(nums), pq.Array(nights))
	return wrap(mapErr(err, errKenfixRoomNotFound), "guardando el uso del año")
}

// ── Revisiones ──────────────────────────────────────────────────────────────

const reviewSelect = `
SELECT r.id, r.room_id, k.number, r.review_date, r.status, r.block_priority, r.block_date, r.details, r.checklist,
       (SELECT b.id FROM kenfix_blocks b WHERE b.hotel_id = r.hotel_id AND b.origin_review_id = r.id
        ORDER BY b.created_at DESC LIMIT 1),
       r.created_by, COALESCE(cu.name, ''), r.created_at, r.updated_by, uu.name, r.updated_at
FROM kenfix_reviews r
JOIN kenfix_rooms k ON k.id = r.room_id
LEFT JOIN users cu ON cu.id = r.created_by
LEFT JOIN users uu ON uu.id = r.updated_by`

func scanReview(sc scanner) (*domain.KenfixReview, error) {
	var v domain.KenfixReview
	var date time.Time
	var priority, blockID, updatedBy, updatedByName sql.NullString
	var blockDate, updatedAt sql.NullTime
	var checklist []byte
	if err := sc.Scan(&v.ID, &v.RoomID, &v.Room, &date, &v.Status, &priority, &blockDate, &v.Details, &checklist, &blockID,
		&v.CreatedByID, &v.CreatedByName, &v.CreatedAt, &updatedBy, &updatedByName, &updatedAt); err != nil {
		return nil, err
	}
	v.Date = domain.DateOf(date)
	if priority.Valid {
		p := domain.Priority(priority.String)
		v.BlockPriority = &p
	}
	if blockDate.Valid {
		d := domain.DateOf(blockDate.Time)
		v.BlockDate = &d
	}
	v.Checklist = []domain.KenfixCheck{}
	if err := json.Unmarshal(checklist, &v.Checklist); err != nil {
		return nil, err
	}
	v.BlockID, v.UpdatedByID, v.UpdatedByName = strPtr(blockID), strPtr(updatedBy), strPtr(updatedByName)
	if updatedAt.Valid {
		v.UpdatedAt = &updatedAt.Time
	}
	v.Photos = []domain.Attachment{}
	return &v, nil
}

func (r *kenfixRepository) Reviews(ctx context.Context, hotelID, roomID string) ([]domain.KenfixReview, error) {
	args := []any{hotelID}
	where := `r.hotel_id = $1`
	if roomID != "" {
		if _, err := uuid.Parse(roomID); err != nil {
			return []domain.KenfixReview{}, nil
		}
		args = append(args, roomID)
		where += ` AND r.room_id = $2`
	}
	rows, err := r.db.QueryContext(ctx, reviewSelect+` WHERE `+where+
		` ORDER BY r.review_date DESC, r.created_at DESC, r.id DESC LIMIT 20000`, args...)
	if err != nil {
		return nil, wrap(err, "listando revisiones")
	}
	defer rows.Close()
	out := []domain.KenfixReview{}
	for rows.Next() {
		v, err := scanReview(rows)
		if err != nil {
			return nil, wrap(err, "leyendo revisiones")
		}
		out = append(out, *v)
	}
	return out, wrap(rows.Err(), "leyendo revisiones")
}

func (r *kenfixRepository) Review(ctx context.Context, hotelID, id string) (*domain.KenfixReview, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NotFound(errKenfixReviewNotFound)
	}
	v, err := scanReview(r.db.QueryRowContext(ctx, reviewSelect+` WHERE r.hotel_id = $1 AND r.id = $2`, hotelID, id))
	return v, wrap(mapErr(err, errKenfixReviewNotFound), "buscando revisión")
}

func (r *kenfixRepository) SaveReview(ctx context.Context, row domain.KenfixReviewRow, create bool,
	decide func(open *domain.KenfixBlock) (domain.KenfixBlockChange, error)) (bool, error) {
	checklist, err := json.Marshal(row.Checklist)
	if err != nil {
		return false, err
	}
	var priority, blockDate any
	if row.BlockPriority != nil {
		priority = string(*row.BlockPriority)
	}
	if row.BlockDate != nil {
		blockDate = string(*row.BlockDate)
	}
	created := false
	err = inTx(ctx, r.db, func(tx *sql.Tx) error {
		// la habitación bloqueada serializa las revisiones y bloqueos de esa habitación
		var roomID string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM kenfix_rooms WHERE hotel_id = $1 AND id = $2 FOR UPDATE`,
			row.HotelID, row.RoomID).Scan(&roomID); err != nil {
			return mapErr(err, errKenfixRoomNotFound)
		}
		if create {
			var id string
			err := tx.QueryRowContext(ctx, `
				INSERT INTO kenfix_reviews (id, hotel_id, room_id, review_date, status, block_priority, block_date, details,
				                            checklist, created_by, created_at)
				VALUES ($1, $2, $3, $4::date, $5, $6, $7::date, $8, $9, $10, $11)
				ON CONFLICT (id) DO NOTHING RETURNING id`,
				row.ID, row.HotelID, row.RoomID, string(row.Date), string(row.Status), priority, blockDate, row.Details,
				checklist, row.ActorID, row.At).Scan(&id)
			if err == sql.ErrNoRows {
				var owner string
				if err := tx.QueryRowContext(ctx, `SELECT hotel_id FROM kenfix_reviews WHERE id = $1`, row.ID).Scan(&owner); err != nil {
					return err
				}
				if !strings.EqualFold(owner, row.HotelID) {
					return domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
				}
				return nil // reintento: no se toca nada
			}
			if err != nil {
				return mapErr(err, errKenfixReviewNotFound)
			}
			created = true
		} else {
			res, err := tx.ExecContext(ctx, `
				UPDATE kenfix_reviews SET review_date = $3::date, status = $4, block_priority = $5, block_date = $6::date,
				       details = $7, checklist = $8, updated_by = $9, updated_at = $10
				WHERE hotel_id = $1 AND id = $2`,
				row.HotelID, row.ID, string(row.Date), string(row.Status), priority, blockDate, row.Details, checklist, row.ActorID, row.At)
			if err != nil {
				return mapErr(err, errKenfixReviewNotFound)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return domain.NotFound(errKenfixReviewNotFound)
			}
		}
		open, err := scanBlock(tx.QueryRowContext(ctx, blockSelect+
			` WHERE b.hotel_id = $1 AND b.room_id = $2 AND b.status = 'OPEN' FOR UPDATE OF b`, row.HotelID, row.RoomID))
		if err == sql.ErrNoRows {
			open, err = nil, nil
		}
		if err != nil {
			return err
		}
		ch, err := decide(open)
		if err != nil {
			return err
		}
		return applyBlockChange(ctx, tx, row, ch)
	})
	return created, wrap(mapErr(err, errKenfixReviewNotFound), "guardando revisión")
}

func applyBlockChange(ctx context.Context, tx *sql.Tx, row domain.KenfixReviewRow, ch domain.KenfixBlockChange) error {
	b := ch.Block
	var blockDate any
	if b.BlockDate != nil {
		blockDate = string(*b.BlockDate)
	}
	switch ch.Action {
	case domain.BlockActionCreate:
		_, err := tx.ExecContext(ctx, `
			INSERT INTO kenfix_blocks (hotel_id, room_id, origin_review_id, immediate, priority, details, detected_on, block_date)
			VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8::date)`,
			row.HotelID, row.RoomID, nullStr(b.OriginReviewID), b.Immediate, string(b.Priority), b.Details, string(b.DetectedOn), blockDate)
		return err
	case domain.BlockActionUpdate:
		_, err := tx.ExecContext(ctx, `
			UPDATE kenfix_blocks SET origin_review_id = $3, immediate = $4, priority = $5, details = $6, detected_on = $7::date,
			       block_date = $8::date, updated_at = now()
			WHERE hotel_id = $1 AND id = $2`,
			row.HotelID, ch.BlockID, nullStr(b.OriginReviewID), b.Immediate, string(b.Priority), b.Details, string(b.DetectedOn), blockDate)
		return err
	case domain.BlockActionDone, domain.BlockActionCancel:
		status := domain.BlockDone
		if ch.Action == domain.BlockActionCancel {
			status = domain.BlockCancelled
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE kenfix_blocks SET status = $3, closed_at = $4, closed_by = $5, updated_at = now()
			WHERE hotel_id = $1 AND id = $2 AND status = 'OPEN'`, row.HotelID, ch.BlockID, string(status), row.At, row.ActorID)
		return err
	}
	return nil
}

func (r *kenfixRepository) DeleteReview(ctx context.Context, hotelID, id, actorID string, at time.Time) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NotFound(errKenfixReviewNotFound)
	}
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE kenfix_blocks SET status = 'CANCELLED', closed_at = $3, closed_by = $4, updated_at = now()
			WHERE hotel_id = $1 AND origin_review_id = $2 AND status = 'OPEN'`, hotelID, id, at, actorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE hotel_id = $1 AND owner_type = 'KENFIX_REVIEW' AND owner_id = $2`,
			hotelID, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM kenfix_reviews WHERE hotel_id = $1 AND id = $2`, hotelID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return domain.NotFound(errKenfixReviewNotFound)
		}
		return nil
	})
	return wrap(mapErr(err, errKenfixReviewNotFound), "borrando revisión")
}

// ── Bloqueos ────────────────────────────────────────────────────────────────

const blockSelect = `
SELECT b.id, b.room_id, k.number, b.immediate, b.priority, b.details, b.detected_on, b.block_date, b.return_date, b.status,
       b.origin_review_id, COALESCE(r.checklist, '[]'::jsonb), b.closed_at, b.closed_by, cb.name, b.created_at, b.updated_at
FROM kenfix_blocks b
JOIN kenfix_rooms k ON k.id = b.room_id
LEFT JOIN kenfix_reviews r ON r.id = b.origin_review_id
LEFT JOIN users cb ON cb.id = b.closed_by`

func scanBlock(sc scanner) (*domain.KenfixBlock, error) {
	var b domain.KenfixBlock
	var detected time.Time
	var blockDate, returnDate, closedAt sql.NullTime
	var origin, closedBy, closedByName sql.NullString
	var checklist []byte
	if err := sc.Scan(&b.ID, &b.RoomID, &b.Room, &b.Immediate, &b.Priority, &b.Details, &detected, &blockDate, &returnDate,
		&b.Status, &origin, &checklist, &closedAt, &closedBy, &closedByName, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	b.DetectedOn = domain.DateOf(detected)
	if blockDate.Valid {
		d := domain.DateOf(blockDate.Time)
		b.BlockDate = &d
	}
	if returnDate.Valid {
		d := domain.DateOf(returnDate.Time)
		b.ReturnDate = &d
	}
	if closedAt.Valid {
		b.ClosedAt = &closedAt.Time
	}
	b.OriginReviewID, b.ClosedByID, b.ClosedByName = strPtr(origin), strPtr(closedBy), strPtr(closedByName)
	var cl []domain.KenfixCheck
	if err := json.Unmarshal(checklist, &cl); err != nil {
		return nil, err
	}
	b.ProblemItems = domain.ProblemItems(cl)
	b.Photos = []domain.Attachment{}
	return &b, nil
}

func (r *kenfixRepository) Blocks(ctx context.Context, hotelID string, status domain.KenfixBlockStatus, closedSince *time.Time, limit int) ([]domain.KenfixBlock, error) {
	var rows *sql.Rows
	var err error
	if status == domain.BlockOpen {
		rows, err = r.db.QueryContext(ctx, blockSelect+` WHERE b.hotel_id = $1 AND b.status = 'OPEN'
			ORDER BY CASE b.priority WHEN 'ALTA' THEN 0 WHEN 'MEDIA' THEN 1 ELSE 2 END, b.detected_on, k.number LIMIT $2`, hotelID, limit)
	} else {
		since := time.Time{}
		if closedSince != nil {
			since = *closedSince
		}
		rows, err = r.db.QueryContext(ctx, blockSelect+` WHERE b.hotel_id = $1 AND b.status IN ('DONE', 'CANCELLED') AND b.closed_at >= $2
			ORDER BY b.closed_at DESC, b.id DESC LIMIT $3`, hotelID, since, limit)
	}
	if err != nil {
		return nil, wrap(err, "listando bloqueos")
	}
	defer rows.Close()
	out := []domain.KenfixBlock{}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, wrap(err, "leyendo bloqueos")
		}
		out = append(out, *b)
	}
	return out, wrap(rows.Err(), "leyendo bloqueos")
}

func (r *kenfixRepository) Block(ctx context.Context, hotelID, id string) (*domain.KenfixBlock, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NotFound(errKenfixBlockNotFound)
	}
	b, err := scanBlock(r.db.QueryRowContext(ctx, blockSelect+` WHERE b.hotel_id = $1 AND b.id = $2`, hotelID, id))
	return b, wrap(mapErr(err, errKenfixBlockNotFound), "buscando bloqueo")
}

func (r *kenfixRepository) UpdateBlock(ctx context.Context, hotelID, id string, change func(cur domain.KenfixBlock) (domain.KenfixBlock, error)) (*domain.KenfixBlock, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NotFound(errKenfixBlockNotFound)
	}
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		cur, err := scanBlock(tx.QueryRowContext(ctx, blockSelect+` WHERE b.hotel_id = $1 AND b.id = $2 FOR UPDATE OF b`, hotelID, id))
		if err != nil {
			return mapErr(err, errKenfixBlockNotFound)
		}
		next, err := change(*cur)
		if err != nil {
			return err
		}
		var blockDate, returnDate, closedAt, closedBy any
		if next.BlockDate != nil {
			blockDate = string(*next.BlockDate)
		}
		if next.ReturnDate != nil {
			returnDate = string(*next.ReturnDate)
		}
		if next.ClosedAt != nil {
			closedAt = *next.ClosedAt
		}
		if next.ClosedByID != nil {
			closedBy = *next.ClosedByID
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE kenfix_blocks SET immediate = $3, priority = $4, details = $5, block_date = $6::date, return_date = $7::date,
			       status = $8, closed_at = $9, closed_by = $10, updated_at = now()
			WHERE hotel_id = $1 AND id = $2`,
			hotelID, id, next.Immediate, string(next.Priority), next.Details, blockDate, returnDate, string(next.Status), closedAt, closedBy)
		return err
	})
	if err != nil {
		return nil, wrap(mapErr(err, errKenfixBlockNotFound), "editando bloqueo")
	}
	return r.Block(ctx, hotelID, id)
}

// ── Lista de libres ─────────────────────────────────────────────────────────

func (r *kenfixRepository) Vacancy(ctx context.Context, hotelID string, day domain.Date) (*domain.KenfixVacancyList, error) {
	var l domain.KenfixVacancyList
	var date time.Time
	var items []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT v.list_date, v.loaded_at, v.loaded_by, COALESCE(u.name, ''), v.items
		FROM kenfix_vacancy_lists v LEFT JOIN users u ON u.id = v.loaded_by
		WHERE v.hotel_id = $1 AND v.list_date = $2::date`, hotelID, string(day)).Scan(&date, &l.LoadedAt, &l.LoadedByID, &l.LoadedByName, &items)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err, "leyendo la lista de libres")
	}
	l.Date = domain.DateOf(date)
	if err := json.Unmarshal(items, &l.Items); err != nil {
		return nil, wrap(err, "leyendo la lista de libres")
	}
	return &l, nil
}

func (r *kenfixRepository) SaveVacancy(ctx context.Context, hotelID string, l domain.KenfixVacancyList) error {
	items, err := json.Marshal(l.Items)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO kenfix_vacancy_lists (hotel_id, list_date, loaded_at, loaded_by, items) VALUES ($1, $2::date, $3, $4, $5)
		ON CONFLICT (hotel_id, list_date) DO UPDATE SET loaded_at = EXCLUDED.loaded_at, loaded_by = EXCLUDED.loaded_by, items = EXCLUDED.items`,
		hotelID, string(l.Date), l.LoadedAt, l.LoadedByID, items)
	return wrap(mapErr(err, "hotel no encontrado"), "guardando la lista de libres")
}

// ── Log de cambios ──────────────────────────────────────────────────────────

func (r *kenfixRepository) AddAudit(ctx context.Context, a domain.NewKenfixAudit) error {
	var room any
	if a.Room != nil {
		room = *a.Room
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO kenfix_audit_log (hotel_id, entity, entity_id, room, action, summary, actor_id, at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, a.HotelID, a.Entity, a.EntityID, room, a.Action, a.Summary, a.ActorID, a.At)
	return wrap(err, "guardando el log de Ken-Fix")
}

func (r *kenfixRepository) Audit(ctx context.Context, hotelID string, q domain.PageQuery) (domain.Page[domain.KenfixAuditEntry], error) {
	page := domain.Page[domain.KenfixAuditEntry]{Items: []domain.KenfixAuditEntry{}}
	limit := q.LimitOr(50, 200)
	args := []any{hotelID}
	where := `a.hotel_id = $1`
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return page, err
	}
	if cur != nil {
		t, err := cur.Time()
		if err != nil {
			return page, err
		}
		if _, err := uuid.Parse(cur.ID); err != nil {
			return page, domain.FieldError("before", "cursor inválido")
		}
		args = append(args, t, cur.ID)
		where += ` AND (a.at, a.id) < ($2, $3::uuid)`
	}
	args = append(args, limit+1)
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id, a.entity, a.entity_id, a.room, a.action, a.summary, a.actor_id, COALESCE(u.name, ''), a.at
		FROM kenfix_audit_log a LEFT JOIN users u ON u.id = a.actor_id
		WHERE `+where+` ORDER BY a.at DESC, a.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return page, wrap(err, "listando el log de Ken-Fix")
	}
	defer rows.Close()
	for rows.Next() {
		var e domain.KenfixAuditEntry
		var room sql.NullInt64
		if err := rows.Scan(&e.ID, &e.Entity, &e.EntityID, &room, &e.Action, &e.Summary, &e.ActorID, &e.ActorName, &e.At); err != nil {
			return page, wrap(err, "leyendo el log de Ken-Fix")
		}
		if room.Valid {
			v := int(room.Int64)
			e.Room = &v
		}
		page.Items = append(page.Items, e)
	}
	if err := rows.Err(); err != nil {
		return page, wrap(err, "leyendo el log de Ken-Fix")
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.TimeCursor(last.At, last.ID)
	}
	return page, nil
}
