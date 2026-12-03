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
	reports ports.ReportRepository
	orders  ports.OrderRepository
	hotels  ports.HotelRepository
	now     ports.Clock
}

func NewReportService(reports ports.ReportRepository, orders ports.OrderRepository, hotels ports.HotelRepository, now ports.Clock) ports.ReportService {
	if now == nil {
		now = time.Now
	}
	return &reportService{reports: reports, orders: orders, hotels: hotels, now: now}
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
