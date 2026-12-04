package services

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// maxExportRows limita la exportación.
const maxExportRows = 5000

// reportService: reportes del hotel calculados desde las órdenes (solo ADMIN).
type reportService struct {
	reports     ports.ReportRepository
	orders      ports.OrderRepository
	hotels      ports.HotelRepository
	controls    ports.ControlRepository
	consumption ports.ConsumptionRepository
	now         ports.Clock
}

type ReportDeps struct {
	Reports     ports.ReportRepository
	Orders      ports.OrderRepository
	Hotels      ports.HotelRepository
	Controls    ports.ControlRepository
	Consumption ports.ConsumptionRepository
	Clock       ports.Clock
}

func NewReportService(d ReportDeps) ports.ReportService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &reportService{reports: d.Reports, orders: d.Orders, hotels: d.Hotels, controls: d.Controls, consumption: d.Consumption, now: d.Clock}
}

func (s *reportService) scope(ctx context.Context, p domain.Principal, q domain.ReportQuery) (*domain.Hotel, domain.TimeRange, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, domain.TimeRange{}, err
	}
	hotel, err := s.hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, domain.TimeRange{}, err
	}
	r, err := domain.ReportRange(q, *hotel, s.now())
	return hotel, r, err
}

func minutes(v *float64) int {
	if v == nil {
		return 0
	}
	return int(math.Round(*v))
}

func percent(part, total int) int {
	if total == 0 {
		return 0
	}
	return int(math.Round(float64(part) * 100 / float64(total)))
}

func (s *reportService) GetSummary(ctx context.Context, p domain.Principal, q domain.ReportQuery) (*domain.ReportSummary, error) {
	_, r, err := s.scope(ctx, p, q)
	if err != nil {
		return nil, err
	}
	st, err := s.reports.Stats(ctx, p.HotelID, r)
	if err != nil {
		return nil, err
	}
	sectors, err := s.reports.BySector(ctx, p.HotelID, r)
	if err != nil {
		return nil, err
	}
	out := &domain.ReportSummary{
		From: r.FromDate, To: r.ToDate, TotalIncidents: st.Total, TotalIncidentsThisMonth: st.Total,
		ResolvedCount: st.Resolved, OpenCount: st.Open, AvgResolutionTimeMinutes: minutes(st.AvgResolutionMinutes),
		MostAffectedSector: "Sin datos de sector", ResolutionSuccessRate: "0.0%",
	}
	if len(sectors) > 0 {
		out.MostAffectedSector = sectors[0].Name
	}
	if st.Total > 0 {
		out.ResolutionSuccessRate = fmt.Sprintf("%.1f%%", float64(st.Resolved)*100/float64(st.Total))
	}
	return out, nil
}

func (s *reportService) GetRecurring(ctx context.Context, p domain.Principal, q domain.ReportQuery) ([]domain.RecurringIncident, error) {
	_, r, err := s.scope(ctx, p, q)
	if err != nil {
		return nil, err
	}
	st, err := s.reports.Stats(ctx, p.HotelID, r)
	if err != nil {
		return nil, err
	}
	rows, err := s.reports.ByFailureType(ctx, p.HotelID, r, 10)
	if err != nil {
		return nil, err
	}
	out := make([]domain.RecurringIncident, 0, len(rows))
	for i, row := range rows {
		color := "BLUE"
		switch i {
		case 0:
			color = "RED"
		case 1:
			color = "YELLOW"
		}
		id := "ft-" + strings.ToLower(row.Name)
		if row.FailureTypeID != nil {
			id = *row.FailureTypeID
		}
		out = append(out, domain.RecurringIncident{
			ID: id, FailureTypeID: row.FailureTypeID, Rank: i + 1, Title: row.Name, Category: row.Name, Count: row.Count,
			Percentage: percent(row.Count, st.Total), CommonLocation: row.TopSector,
			AvgResolutionMinutes: minutes(row.AvgResolutionMinutes), HighlightColor: color,
		})
	}
	return out, nil
}

func (s *reportService) GetSectors(ctx context.Context, p domain.Principal, q domain.ReportQuery) ([]domain.SectorDistribution, error) {
	_, r, err := s.scope(ctx, p, q)
	if err != nil {
		return nil, err
	}
	rows, err := s.reports.BySector(ctx, p.HotelID, r)
	if err != nil {
		return nil, err
	}
	total := 0
	for _, row := range rows {
		total += row.Count
	}
	out := make([]domain.SectorDistribution, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.SectorDistribution{SectorID: row.SectorID, Sector: row.Name, Count: row.Count, Percentage: percent(row.Count, total)})
	}
	return out, nil
}

func notAll(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "ALL") {
		return ""
	}
	return strings.TrimSpace(s)
}

func (s *reportService) ExportReport(ctx context.Context, p domain.Principal, req domain.ExportReportRequest) ([]domain.Order, *time.Location, error) {
	hotel, r, err := s.scope(ctx, p, domain.ReportQuery{Timeframe: req.DateRange, From: req.From, To: req.To})
	if err != nil {
		return nil, nil, err
	}
	f := domain.OrderFilter{
		Status: notAll(req.Status), Priority: notAll(req.Priority), Location: notAll(req.Location),
		FailureType: notAll(req.FailureType), From: r.From, To: r.To,
	}
	if f.Status != "" && !domain.OrderStatus(strings.ToUpper(f.Status)).Valid() {
		return nil, nil, domain.FieldError("status", "estado inválido")
	}
	page, err := s.orders.List(ctx, p.HotelID, f, domain.PageQuery{Limit: maxExportRows})
	if err != nil {
		return nil, nil, err
	}
	return page.Items, hotel.Location(), nil
}

// maxRunPages limita las páginas de controles que se leen para el cumplimiento
// de rutinas (200 por página: alcanza para un año con varias rutinas por día).
const maxRunPages = 30

// GetKPIs: indicadores del período, el período anterior, la serie y las
// fallas recurrentes (solo ADMIN).
func (s *reportService) GetKPIs(ctx context.Context, p domain.Principal, q domain.ReportQuery) (*domain.KPIReport, error) {
	hotel, r, err := s.scope(ctx, p, q)
	if err != nil {
		return nil, err
	}
	period, err := domain.NewKPIPeriod(r, hotel.Location())
	if err != nil {
		return nil, err
	}
	now := s.now()
	prev := period.Previous()
	// Se leen las órdenes desde 30 días antes del período anterior (para ver si
	// una falla es repetida) hasta 30 días después del final (reincidencias).
	facts, err := s.reports.OrderFacts(ctx, p.HotelID, prev.Start().Add(-domain.RepeatWindow), period.End().Add(domain.RepeatWindow), domain.KPIMaxFacts)
	if err != nil {
		return nil, err
	}
	today := hotel.LocalDate(now)
	to := period.To
	if to > today {
		to = today
	}
	routines, err := s.routineDays(ctx, p.HotelID, prev.From, to)
	if err != nil {
		return nil, err
	}
	out := domain.ComputeKPIs(period, domain.KPIInput{
		Facts: facts, Routines: routines, Rooms: hotel.TotalRooms, Now: now, Truncated: len(facts) >= domain.KPIMaxFacts,
	})
	return &out, nil
}

// routineDays cuenta, por día, las rutinas esperadas (los turnos de cada
// plantilla activa más la lectura de consumos) y las hechas.
func (s *reportService) routineDays(ctx context.Context, hotelID string, from, to domain.Date) (map[domain.Date]domain.RoutineDay, error) {
	out := map[domain.Date]domain.RoutineDay{}
	if from > to {
		return out, nil
	}
	templates, err := s.controls.ListTemplates(ctx, hotelID, "", false)
	if err != nil {
		return nil, err
	}
	expected := 1 // la lectura de consumos del día
	shifts := map[string]map[domain.Shift]bool{}
	for _, t := range templates {
		shifts[t.ID] = map[domain.Shift]bool{}
		for _, sh := range t.ExpectedShifts {
			shifts[t.ID][sh] = true
			expected++
		}
	}
	type slot struct {
		day      domain.Date
		template string
		shift    domain.Shift
	}
	done := map[slot]bool{}
	q := domain.PageQuery{Limit: 200}
	for i := 0; i < maxRunPages; i++ {
		page, err := s.controls.ListRuns(ctx, hotelID, domain.ControlRunFilter{From: &from, To: &to}, q)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Items {
			if shifts[r.TemplateID][r.Shift] {
				done[slot{r.LocalDate, r.TemplateID, r.Shift}] = true
			}
		}
		if page.NextCursor == "" {
			break
		}
		q.Cursor = page.NextCursor
	}
	readings, err := s.consumption.List(ctx, hotelID, from, to)
	if err != nil {
		return nil, err
	}
	for d := from; d <= to; d = d.AddDays(1) {
		out[d] = domain.RoutineDay{Expected: expected}
	}
	for k := range done {
		if day, ok := out[k.day]; ok {
			day.Done++
			out[k.day] = day
		}
	}
	seen := map[domain.Date]bool{}
	for _, c := range readings {
		if day, ok := out[c.Date]; ok && !seen[c.Date] {
			seen[c.Date] = true
			day.Done++
			out[c.Date] = day
		}
	}
	return out, nil
}
