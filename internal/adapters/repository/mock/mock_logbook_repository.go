package mock

import (
	"context"
	"sort"
	"strings"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type logbookRow struct {
	domain.NewLogbookEntry
	resolvedAt     *time.Time
	resolvedBy     *string
	resolutionNote *string
	createdAt      time.Time
}

type logbookRepository struct{ s *Store }

func NewLogbookRepository(s *Store) ports.LogbookRepository { return &logbookRepository{s: s} }

func (s *Store) logbookView(row *logbookRow) domain.LogbookEntry {
	e := domain.LogbookEntry{
		ID: row.ID, SectorID: row.SectorID, Place: row.Place, Text: row.Text, OccurredAt: row.OccurredAt,
		LocalDate: row.LocalDate, StartTime: row.StartTime, EndTime: row.EndTime, AuthorID: row.AuthorID,
		Pending: row.Pending, PendingNote: row.PendingNote, ResolvedAt: row.resolvedAt, ResolvedByID: row.resolvedBy,
		ResolutionNote: row.resolutionNote, CreatedAt: row.createdAt,
	}
	if u, ok := s.users[row.AuthorID]; ok {
		e.AuthorName = u.Name
	}
	if row.resolvedBy != nil {
		if u, ok := s.users[*row.resolvedBy]; ok {
			e.ResolvedByName = ptr(u.Name)
		}
	}
	if row.SectorID != nil {
		if c := s.catalogFind(domain.CatalogSector, row.HotelID, func(c *catalogRow) bool { return c.ID == *row.SectorID }); c != nil {
			e.Sector = ptr(c.Name)
			e.Location = domain.BuildLocation(c.Name, row.Place)
		}
	} else if row.Place != nil {
		e.Location = *row.Place
	}
	return e
}

func (r *logbookRepository) List(_ context.Context, hotelID string, f domain.LogbookFilter, q domain.PageQuery) (domain.Page[domain.LogbookEntry], error) {
	cur, err := domain.DecodeCursor(q.Cursor)
	if err != nil {
		return domain.Page[domain.LogbookEntry]{}, err
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var rows []*logbookRow
	for _, row := range r.s.logbook {
		if row.HotelID != hotelID ||
			(f.SectorID != "" && (row.SectorID == nil || *row.SectorID != f.SectorID)) ||
			(f.Pending != nil && row.Pending != *f.Pending) ||
			(f.From != nil && row.LocalDate < *f.From) || (f.To != nil && row.LocalDate > *f.To) {
			continue
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].OccurredAt.Equal(rows[j].OccurredAt) {
			return rows[i].OccurredAt.After(rows[j].OccurredAt)
		}
		return rows[i].ID > rows[j].ID
	})
	limit := q.LimitOr(50, 200)
	page := domain.Page[domain.LogbookEntry]{Items: []domain.LogbookEntry{}}
	for _, row := range rows {
		if cur != nil {
			t, err := cur.Time()
			if err != nil {
				return page, err
			}
			if row.OccurredAt.After(t) || (row.OccurredAt.Equal(t) && row.ID >= cur.ID) {
				continue
			}
		}
		if len(page.Items) == limit {
			last := page.Items[limit-1]
			page.NextCursor = domain.TimeCursor(last.OccurredAt, last.ID)
			break
		}
		page.Items = append(page.Items, r.s.logbookView(row))
	}
	return page, nil
}

func (r *logbookRepository) Get(_ context.Context, hotelID, id string) (*domain.LogbookEntry, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.logbook[strings.ToLower(id)]
	if !ok || row.HotelID != hotelID {
		return nil, domain.NotFound("novedad no encontrada")
	}
	e := r.s.logbookView(row)
	return &e, nil
}

func (r *logbookRepository) Create(_ context.Context, e domain.NewLogbookEntry) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if existing, ok := r.s.logbook[e.ID]; ok {
		if existing.HotelID != e.HotelID {
			return false, domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
		}
		return false, nil
	}
	r.s.logbook[e.ID] = &logbookRow{NewLogbookEntry: e, createdAt: r.s.now()}
	return true, nil
}

func (r *logbookRepository) Resolve(_ context.Context, hotelID, id, userID string, at time.Time, note *string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	row, ok := r.s.logbook[strings.ToLower(id)]
	if !ok || row.HotelID != hotelID {
		return domain.NotFound("novedad no encontrada")
	}
	if !row.Pending {
		return domain.Conflict("NOT_PENDING", "la novedad no está pendiente")
	}
	row.Pending, row.resolvedAt, row.resolvedBy, row.resolutionNote = false, &at, &userID, note
	return nil
}

func (r *logbookRepository) CountPending(_ context.Context, hotelID string) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n := 0
	for _, row := range r.s.logbook {
		if row.HotelID == hotelID && row.Pending {
			n++
		}
	}
	return n, nil
}
