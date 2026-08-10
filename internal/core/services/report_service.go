package services

import (
	"context"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type reportService struct {
	reportRepo ports.ReportRepository
	orderRepo  ports.OrderRepository
}

func NewReportService(reportRepo ports.ReportRepository, orderRepo ports.OrderRepository) ports.ReportService {
	return &reportService{
		reportRepo: reportRepo,
		orderRepo:  orderRepo,
	}
}

func (s *reportService) GetSummary(ctx context.Context, timeframe string) (*domain.ReportSummary, error) {
	return s.reportRepo.GetSummary(ctx, timeframe)
}

func (s *reportService) GetRecurring(ctx context.Context, timeframe string) ([]domain.RecurringIncident, error) {
	return s.reportRepo.GetRecurring(ctx, timeframe)
}

func (s *reportService) GetSectors(ctx context.Context, timeframe string) ([]domain.SectorDistribution, error) {
	return s.reportRepo.GetSectors(ctx, timeframe)
}

func (s *reportService) ExportReport(ctx context.Context, req domain.ExportReportRequest) ([]domain.Order, error) {
	params := domain.OrderFilterParams{}

	if req.Status != "" && req.Status != "ALL" {
		params.Status = req.Status
	}
	if req.Priority != "" && req.Priority != "ALL" {
		params.Priority = req.Priority
	}
	if req.Location != "" && req.Location != "ALL" {
		params.Location = req.Location
	}
	if req.FailureType != "" && req.FailureType != "ALL" {
		params.FailureType = req.FailureType
	}

	return s.orderRepo.GetAll(ctx, params)
}
