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

func (s *reportService) GetSummary(ctx context.Context) (*domain.ReportSummary, error) {
	return s.reportRepo.GetSummary(ctx)
}

func (s *reportService) GetRecurring(ctx context.Context) ([]domain.RecurringIncident, error) {
	return s.reportRepo.GetRecurring(ctx)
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
