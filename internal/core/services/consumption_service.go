package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// maxConsumptionRange limita los listados de consumos (días).
const maxConsumptionRange = 366

// consumptionService: lecturas diarias de gas y agua (técnicos y administradores).
type consumptionService struct {
	readings ports.ConsumptionRepository
	hotels   ports.HotelRepository
	now      ports.Clock
}

func NewConsumptionService(readings ports.ConsumptionRepository, hotels ports.HotelRepository, now ports.Clock) ports.ConsumptionService {
	if now == nil {
		now = time.Now
	}
	return &consumptionService{readings: readings, hotels: hotels, now: now}
}

func (s *consumptionService) Meters(ctx context.Context, p domain.Principal, includeInactive bool) ([]domain.Meter, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	return s.readings.Meters(ctx, p.HotelID, includeInactive)
}

func computeAll(list []domain.ConsumptionReading, kitchens int) {
	for i := range list {
		list[i].Compute(kitchens)
	}
}

// kitchens es la cantidad de cocinas del hotel, para el gas por cocina.
func (s *consumptionService) kitchens(ctx context.Context, hotelID string) (int, error) {
	hotel, err := s.hotels.GetByID(ctx, hotelID)
	if err != nil {
		return 0, err
	}
	return hotel.Kitchens, nil
}

// List: por defecto los últimos 30 días; como máximo 366.
func (s *consumptionService) List(ctx context.Context, p domain.Principal, from, to string) ([]domain.ConsumptionReading, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	hotel, err := s.hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	end := hotel.LocalDate(s.now())
	if to != "" {
		if end, err = domain.ParseDate("to", to); err != nil {
			return nil, err
		}
	}
	start := end.AddDays(-30)
	if from != "" {
		if start, err = domain.ParseDate("from", from); err != nil {
			return nil, err
		}
	}
	if start > end {
		return nil, domain.FieldError("from", "from no puede ser posterior a to")
	}
	if start < end.AddDays(-maxConsumptionRange) {
		return nil, domain.FieldError("from", "el rango puede ser de hasta 366 días")
	}
	list, err := s.readings.List(ctx, p.HotelID, start, end)
	if err != nil {
		return nil, err
	}
	computeAll(list, hotel.Kitchens)
	return list, nil
}

func (s *consumptionService) Latest(ctx context.Context, p domain.Principal) (*domain.ConsumptionReading, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	r, err := s.readings.Latest(ctx, p.HotelID)
	if err != nil || r == nil {
		return nil, err
	}
	kitchens, err := s.kitchens(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	r.Compute(kitchens)
	return r, nil
}

func (s *consumptionService) Get(ctx context.Context, p domain.Principal, id string) (*domain.ConsumptionReading, error) {
	if err := requireStaff(p); err != nil {
		return nil, err
	}
	r, err := s.readings.Get(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	kitchens, err := s.kitchens(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	r.Compute(kitchens)
	return r, nil
}

func (s *consumptionService) Create(ctx context.Context, p domain.Principal, req domain.CreateConsumptionReadingRequest) (*domain.ConsumptionReading, bool, error) {
	if err := requireStaff(p); err != nil {
		return nil, false, err
	}
	id := uuid.NewString()
	if strings.TrimSpace(req.ID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(req.ID))
		if err != nil {
			return nil, false, domain.FieldError("id", "el id tiene que ser un UUID generado por el cliente")
		}
		id = parsed.String()
		// Reintento: se devuelve la lectura guardada.
		if existing, err := s.Get(ctx, p, id); err == nil {
			return existing, false, nil
		} else if !domain.IsKind(err, domain.KindNotFound) {
			return nil, false, err
		}
	}

	hotel, err := s.hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, false, err
	}
	now := s.now()
	today := hotel.LocalDate(now)
	date := today
	if req.Date != "" {
		if date, err = domain.ParseDate("date", req.Date); err != nil {
			return nil, false, err
		}
		if date > today {
			return nil, false, domain.FieldError("date", "la fecha no puede ser futura")
		}
	}
	if req.OccupiedRooms == nil {
		return nil, false, domain.FieldError("occupiedRooms", "indicá las habitaciones ocupadas")
	}
	if *req.OccupiedRooms < 0 || *req.OccupiedRooms > hotel.TotalRooms {
		return nil, false, domain.FieldError("occupiedRooms", "las habitaciones ocupadas tienen que estar entre 0 y el total del hotel")
	}
	var notes *string
	if req.Notes != nil {
		if n := strings.TrimSpace(*req.Notes); n != "" {
			if len(n) > 2000 {
				return nil, false, domain.FieldError("notes", "las observaciones pueden tener hasta 2000 caracteres")
			}
			notes = &n
		}
	}
	meters, err := s.readings.Meters(ctx, p.HotelID, false)
	if err != nil {
		return nil, false, err
	}
	values, err := domain.BuildMeterValues(meters, req)
	if err != nil {
		return nil, false, err
	}
	created, err := s.readings.Create(ctx, domain.NewConsumptionReading{
		ID: id, HotelID: p.HotelID, Date: date, OccupiedRooms: *req.OccupiedRooms, RecordedBy: p.UserID,
		RecordedAt: now.UTC(), Notes: notes, Values: values,
	}, func(prev, next map[string]domain.MeterNeighbor) error {
		return domain.CheckMonotonic(meters, values, prev, next)
	})
	if err != nil {
		return nil, false, err
	}
	r, err := s.Get(ctx, p, id)
	return r, created, err
}
