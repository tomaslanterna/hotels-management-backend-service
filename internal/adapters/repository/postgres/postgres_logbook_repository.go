package postgres

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

const errEntryNotFound = "novedad no encontrada"

type logbookRepository struct {
	db *sql.DB
}

func NewLogbookRepository(db *sql.DB) ports.LogbookRepository {
	return &logbookRepository{db: db}
}

const logbookSelect = `
SELECT l.id, l.sector_id, s.name, l.place_detail, l.body, l.occurred_at, l.local_date,
       to_char(l.start_time, 'HH24:MI'), to_char(l.end_time, 'HH24:MI'), l.author_id, COALESCE(a.name, ''),
       l.pending, l.pending_note, l.resolved_at, l.resolved_by, rb.name, l.resolution_note, l.created_at
FROM logbook_entries l
LEFT JOIN sectors s ON s.id = l.sector_id
LEFT JOIN users a ON a.id = l.author_id
LEFT JOIN users rb ON rb.id = l.resolved_by`

func scanEntry(sc scanner) (*domain.LogbookEntry, error) {
	var e domain.LogbookEntry
	var sectorID, sector, place, start, end, pendingNote, resolvedBy, resolvedByName, resolution sql.NullString
	var resolvedAt sql.NullTime
	var date time.Time
	if err := sc.Scan(&e.ID, &sectorID, &sector, &place, &e.Text, &e.OccurredAt, &date, &start, &end, &e.AuthorID,
		&e.AuthorName, &e.Pending, &pendingNote, &resolvedAt, &resolvedBy, &resolvedByName, &resolution, &e.CreatedAt); err != nil {
		return nil, err
	}
	e.SectorID, e.Sector, e.Place = strPtr(sectorID), strPtr(sector), strPtr(place)
	e.StartTime, e.EndTime, e.PendingNote = strPtr(start), strPtr(end), strPtr(pendingNote)
	e.ResolvedByID, e.ResolvedByName, e.ResolutionNote = strPtr(resolvedBy), strPtr(resolvedByName), strPtr(resolution)
	if resolvedAt.Valid {
		e.ResolvedAt = &resolvedAt.Time
	}
	e.LocalDate = domain.DateOf(date)
	if e.Sector != nil {
		e.Location = domain.BuildLocation(*e.Sector, e.Place)
	} else if e.Place != nil {
		e.Location = *e.Place
	}
	return &e, nil
}

func (r *logbookRepository) List(ctx context.Context, hotelID string, f domain.LogbookFilter, q domain.PageQuery) (domain.Page[domain.LogbookEntry], error) {
	limit := q.LimitOr(50, 200)
	var b setBuilder
	where := []string{"l.hotel_id = " + b.arg(hotelID)}
	if f.SectorID != "" {
		if _, err := uuid.Parse(f.SectorID); err != nil {
			return domain.Page[domain.LogbookEntry]{Items: []domain.LogbookEntry{}}, nil
		}
		where = append(where, "l.sector_id = "+b.arg(f.SectorID)+"::uuid")
	}
	if f.Pending != nil {
		where = append(where, "l.pending = "+b.arg(*f.Pending))
	}
	if f.From != nil {
		where = append(where, "l.local_date >= "+b.arg(string(*f.From))+"::date")
	}
	if f.To != nil {
		where = append(where, "l.local_date <= "+b.arg(string(*f.To))+"::date")
	}
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.LogbookEntry]{}, err
	}
	if cur != nil {
		t, err := cur.Time()
		if err != nil {
			return domain.Page[domain.LogbookEntry]{}, err
		}
		if _, err := uuid.Parse(cur.ID); err != nil {
			return domain.Page[domain.LogbookEntry]{}, domain.FieldError("before", "cursor inválido")
		}
		where = append(where, "(l.occurred_at, l.id) < ("+b.arg(t)+", "+b.arg(cur.ID)+"::uuid)")
	}
	rows, err := r.db.QueryContext(ctx, logbookSelect+` WHERE `+strings.Join(where, " AND ")+
		` ORDER BY l.occurred_at DESC, l.id DESC LIMIT `+b.arg(limit+1), b.args...)
	if err != nil {
		return domain.Page[domain.LogbookEntry]{}, wrap(err, "listando novedades")
	}
	defer rows.Close()
	page := domain.Page[domain.LogbookEntry]{Items: []domain.LogbookEntry{}}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return page, wrap(err, "leyendo novedades")
		}
		page.Items = append(page.Items, *e)
	}
	if err := rows.Err(); err != nil {
		return page, wrap(err, "leyendo novedades")
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = domain.TimeCursor(last.OccurredAt, last.ID)
	}
	return page, nil
}

func (r *logbookRepository) Get(ctx context.Context, hotelID, id string) (*domain.LogbookEntry, error) {
	e, err := scanEntry(r.db.QueryRowContext(ctx, logbookSelect+` WHERE l.hotel_id = $1 AND l.id = $2`, hotelID, id))
	return e, wrap(mapErr(err, errEntryNotFound), "buscando novedad")
}

func (r *logbookRepository) Create(ctx context.Context, e domain.NewLogbookEntry) (bool, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO logbook_entries (id, hotel_id, sector_id, place_detail, body, occurred_at, local_date,
		                             start_time, end_time, author_id, pending, pending_note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (id) DO NOTHING
		RETURNING id`,
		e.ID, e.HotelID, nullStr(e.SectorID), nullStr(e.Place), e.Text, e.OccurredAt, string(e.LocalDate),
		nullStr(e.StartTime), nullStr(e.EndTime), e.AuthorID, e.Pending, nullStr(e.PendingNote)).Scan(&id)
	if err == nil {
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, wrap(mapErr(err, errEntryNotFound), "guardando novedad")
	}
	var owner string
	if err := r.db.QueryRowContext(ctx, `SELECT hotel_id FROM logbook_entries WHERE id = $1`, e.ID).Scan(&owner); err != nil {
		return false, wrap(err, "buscando novedad")
	}
	if !strings.EqualFold(owner, e.HotelID) {
		return false, domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
	}
	return false, nil
}

func (r *logbookRepository) Resolve(ctx context.Context, hotelID, id, userID string, at time.Time, note *string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE logbook_entries
		SET pending = false, resolved_at = $3, resolved_by = $4, resolution_note = $5
		WHERE hotel_id = $1 AND id = $2 AND pending`, hotelID, id, at, userID, nullStr(note))
	if err != nil {
		return wrap(mapErr(err, errEntryNotFound), "resolviendo novedad")
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	if _, err := r.Get(ctx, hotelID, id); err != nil {
		return err
	}
	return domain.Conflict("NOT_PENDING", "la novedad no está pendiente")
}

func (r *logbookRepository) CountPending(ctx context.Context, hotelID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM logbook_entries WHERE hotel_id = $1 AND pending`, hotelID).Scan(&n)
	return n, wrap(err, "contando novedades pendientes")
}
