package services

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// reportService: reportes del hotel (solo ADMIN).
type reportService struct {
	reports ports.ReportRepository
	orders  ports.OrderRepository
}

func NewReportService(reports ports.ReportRepository, orders ports.OrderRepository) ports.ReportService {
	return &reportService{reports: reports, orders: orders}
}

func (s *reportService) GetSummary(ctx context.Context, p domain.Principal, timeframe string) (*domain.ReportSummary, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	return s.reports.GetSummary(ctx, p.HotelID, timeframe)
}

func (s *reportService) GetRecurring(ctx context.Context, p domain.Principal, timeframe string) ([]domain.RecurringIncident, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	return s.reports.GetRecurring(ctx, p.HotelID, timeframe)
}

func (s *reportService) GetSectors(ctx context.Context, p domain.Principal, timeframe string) ([]domain.SectorDistribution, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	return s.reports.GetSectors(ctx, p.HotelID, timeframe)
}

func (s *reportService) ExportReport(ctx context.Context, p domain.Principal, req domain.ExportReportRequest) ([]domain.Order, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	f := domain.OrderFilter{}
	if req.Status != "ALL" {
		f.Status = req.Status
	}
	if req.Priority != "ALL" {
		f.Priority = req.Priority
	}
	if req.Location != "ALL" {
		f.Location = req.Location
	}
	if req.FailureType != "ALL" {
		f.FailureType = req.FailureType
	}
	page, err := s.orders.List(ctx, p.HotelID, f, domain.PageQuery{Limit: 5000})
	return page.Items, err
}
