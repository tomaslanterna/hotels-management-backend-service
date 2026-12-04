package mock

import (
	"context"
	"sort"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type reportRepository struct{ s *Store }

func NewReportRepository(s *Store) ports.ReportRepository { return &reportRepository{s: s} }

// inRange: órdenes del hotel creadas en el período.
func (r *reportRepository) inRange(hotelID string, rng domain.TimeRange) []*orderRow {
	var out []*orderRow
	for _, o := range r.s.orders {
		if o.hotelID != hotelID || (rng.From != nil && o.CreatedAt.Before(*rng.From)) || (rng.To != nil && !o.CreatedAt.Before(*rng.To)) {
			continue
		}
		out = append(out, o)
	}
	return out
}

func resolutionMinutes(o *orderRow) (float64, bool) {
	if o.Status != domain.StatusResolved || o.ResolvedAt == nil || o.ResolvedAt.Before(o.CreatedAt) {
		return 0, false
	}
	return o.ResolvedAt.Sub(o.CreatedAt).Minutes(), true
}

type avgAcc struct {
	sum float64
	n   int
}

func (a *avgAcc) add(o *orderRow) {
	if m, ok := resolutionMinutes(o); ok {
		a.sum += m
		a.n++
	}
}

func (a avgAcc) value() *float64 {
	if a.n == 0 {
		return nil
	}
	v := a.sum / float64(a.n)
	return &v
}

func (r *reportRepository) Stats(_ context.Context, hotelID string, rng domain.TimeRange) (domain.OrderStats, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var st domain.OrderStats
	var avg avgAcc
	for _, o := range r.inRange(hotelID, rng) {
		st.Total++
		if o.Status == domain.StatusResolved {
			st.Resolved++
		}
		if o.Status.Open() {
			st.Open++
		}
		avg.add(o)
	}
	st.AvgResolutionMinutes = avg.value()
	return st, nil
}

func (r *reportRepository) ByFailureType(_ context.Context, hotelID string, rng domain.TimeRange, limit int) ([]domain.FailureTypeStat, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	type acc struct {
		stat    domain.FailureTypeStat
		avg     avgAcc
		sectors map[string]int
	}
	groups := map[string]*acc{}
	for _, o := range r.inRange(hotelID, rng) {
		name := o.FailureType
		if name == "" {
			name = "Sin tipo"
		}
		g, ok := groups[name]
		if !ok {
			g = &acc{stat: domain.FailureTypeStat{FailureTypeID: o.FailureTypeID, Name: name}, sectors: map[string]int{}}
			groups[name] = g
		}
		g.stat.Count++
		g.avg.add(o)
		g.sectors[o.Sector]++
	}
	out := []domain.FailureTypeStat{}
	for _, g := range groups {
		best := ""
		for sec, n := range g.sectors {
			if n > g.sectors[best] || (n == g.sectors[best] && sec < best) {
				best = sec
			}
		}
		g.stat.TopSector, g.stat.AvgResolutionMinutes = best, g.avg.value()
		out = append(out, g.stat)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *reportRepository) BySector(_ context.Context, hotelID string, rng domain.TimeRange) ([]domain.SectorStat, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	groups := map[string]*domain.SectorStat{}
	for _, o := range r.inRange(hotelID, rng) {
		g, ok := groups[o.Sector]
		if !ok {
			g = &domain.SectorStat{SectorID: o.SectorID, Name: o.Sector}
			groups[o.Sector] = g
		}
		g.Count++
	}
	out := []domain.SectorStat{}
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (r *reportRepository) OrderFacts(_ context.Context, hotelID string, from, to time.Time, limit int) ([]domain.OrderFact, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	responded := map[string]time.Time{}
	for _, e := range r.s.events {
		if e.hotelID != hotelID || e.Kind != domain.EventStatusChanged || e.ToStatus == nil ||
			(*e.ToStatus != domain.StatusInProgress && *e.ToStatus != domain.StatusResolved) {
			continue
		}
		if t, ok := responded[e.OrderID]; !ok || e.CreatedAt.Before(t) {
			responded[e.OrderID] = e.CreatedAt
		}
	}
	out := []domain.OrderFact{}
	for _, o := range r.s.orders {
		if o.hotelID != hotelID || o.Status == domain.StatusRejected || !o.CreatedAt.Before(to) {
			continue
		}
		if o.CreatedAt.Before(from) && o.ResolvedAt != nil && o.ResolvedAt.Before(from) {
			continue
		}
		f := domain.OrderFact{
			ID: o.ID, CreatedAt: o.CreatedAt, Status: o.Status, Priority: o.Priority, Sector: o.Sector,
			FailureType: o.FailureType, ResolvedAt: o.ResolvedAt, RoomOutOfService: o.RoomOutOfService,
		}
		f.SectorKey = o.Sector
		if o.SectorID != nil {
			f.SectorKey = *o.SectorID
		}
		f.FailureTypeKey = o.FailureType
		if o.FailureTypeID != nil {
			f.FailureTypeKey = *o.FailureTypeID
		}
		if o.PlaceDetail != nil {
			f.Place = *o.PlaceDetail
		}
		if t, ok := responded[o.ID]; ok {
			f.RespondedAt = &t
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
