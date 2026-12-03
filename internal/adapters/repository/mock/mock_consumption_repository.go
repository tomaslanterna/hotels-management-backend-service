package mock

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type meterRow struct {
	domain.Meter
	hotelID string
}

// consumptionData son las tablas de consumos del Store.
type consumptionData struct {
	meters   []*meterRow
	readings map[string]*domain.NewConsumptionReading
}

func init() { provisioners = append(provisioners, provisionMeters) }

func provisionMeters(s *Store, hotelID string) {
	if s.cons.readings == nil {
		s.cons.readings = map[string]*domain.NewConsumptionReading{}
	}
	s.cons.meters = append(s.cons.meters,
		&meterRow{hotelID: hotelID, Meter: domain.Meter{ID: uuid.NewString(), Kind: domain.MeterGas, Name: "Gas", Unit: "m³", Position: 1, Active: true}},
		&meterRow{hotelID: hotelID, Meter: domain.Meter{ID: uuid.NewString(), Kind: domain.MeterWater, Name: "Agua", Unit: "m³", Position: 2, Active: true}},
	)
}

type consumptionRepository struct{ s *Store }

func NewConsumptionRepository(s *Store) ports.ConsumptionRepository {
	return &consumptionRepository{s: s}
}

func (r *consumptionRepository) Meters(_ context.Context, hotelID string, includeInactive bool) ([]domain.Meter, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.Meter{}
	for _, m := range r.s.cons.meters {
		if m.hotelID == hotelID && (m.Active || includeInactive) {
			out = append(out, m.Meter)
		}
	}
	return out, nil
}

// SetMeterActive activa o desactiva un medidor (para tests).
func (s *Store) SetMeterActive(hotelID string, kind domain.MeterKind, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.cons.meters {
		if m.hotelID == hotelID && m.Kind == kind {
			m.Active = active
		}
	}
}

// hotelReadings devuelve las lecturas del hotel por fecha ascendente.
func (s *Store) hotelReadings(hotelID string) []*domain.NewConsumptionReading {
	var list []*domain.NewConsumptionReading
	for _, c := range s.cons.readings {
		if c.HotelID == hotelID {
			list = append(list, c)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Date < list[j].Date })
	return list
}

// view arma la lectura con la siguiente de cada medidor (como LEAD()).
func (s *Store) readingView(c *domain.NewConsumptionReading) domain.ConsumptionReading {
	out := domain.ConsumptionReading{
		ID: c.ID, Date: c.Date, OccupiedRooms: c.OccupiedRooms, RecordedByID: c.RecordedBy,
		RecordedAt: c.RecordedAt, Notes: c.Notes, Readings: []domain.MeterReading{},
	}
	if u, ok := s.users[c.RecordedBy]; ok {
		out.RecordedByName = u.Name
	}
	all := s.hotelReadings(c.HotelID)
	for _, m := range s.cons.meters {
		if m.hotelID != c.HotelID {
			continue
		}
		for _, v := range c.Values {
			if v.MeterID != m.ID {
				continue
			}
			mr := domain.MeterReading{MeterID: m.ID, Kind: m.Kind, Name: m.Name, Unit: m.Unit, Value: v.Value, MeterReplaced: v.Replaced}
		next:
			for _, o := range all {
				if o.Date <= c.Date {
					continue
				}
				for _, ov := range o.Values {
					if ov.MeterID == m.ID {
						mr.Next = &domain.MeterNeighbor{Date: o.Date, Value: ov.Value, Replaced: ov.Replaced}
						break next
					}
				}
			}
			out.Readings = append(out.Readings, mr)
		}
	}
	return out
}

func (r *consumptionRepository) Get(_ context.Context, hotelID, id string) (*domain.ConsumptionReading, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	c, ok := r.s.cons.readings[strings.ToLower(id)]
	if !ok || c.HotelID != hotelID {
		return nil, domain.NotFound("lectura no encontrada")
	}
	v := r.s.readingView(c)
	return &v, nil
}

func (r *consumptionRepository) Latest(_ context.Context, hotelID string) (*domain.ConsumptionReading, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	list := r.s.hotelReadings(hotelID)
	if len(list) == 0 {
		return nil, nil
	}
	v := r.s.readingView(list[len(list)-1])
	return &v, nil
}

func (r *consumptionRepository) List(_ context.Context, hotelID string, from, to domain.Date) ([]domain.ConsumptionReading, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.ConsumptionReading{}
	list := r.s.hotelReadings(hotelID)
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Date >= from && list[i].Date <= to {
			out = append(out, r.s.readingView(list[i]))
		}
	}
	return out, nil
}

func (r *consumptionRepository) Create(_ context.Context, c domain.NewConsumptionReading, check func(prev, next map[string]domain.MeterNeighbor) error) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if existing, ok := r.s.cons.readings[c.ID]; ok {
		if existing.HotelID != c.HotelID {
			return false, domain.Conflict("ID_TAKEN", "ese id ya está en uso; generá uno nuevo")
		}
		return false, nil
	}
	prev, next := map[string]domain.MeterNeighbor{}, map[string]domain.MeterNeighbor{}
	for _, o := range r.s.hotelReadings(c.HotelID) {
		if o.Date == c.Date {
			return false, domain.Conflict("DUPLICATE", "ya hay una lectura cargada para ese día")
		}
		for _, v := range o.Values {
			n := domain.MeterNeighbor{Date: o.Date, Value: v.Value, Replaced: v.Replaced}
			if o.Date < c.Date {
				prev[v.MeterID] = n // ascendente: queda la más cercana
			} else if _, seen := next[v.MeterID]; !seen {
				next[v.MeterID] = n
			}
		}
	}
	if err := check(prev, next); err != nil {
		return false, err
	}
	cp := c
	cp.Values = append([]domain.NewMeterValue(nil), c.Values...)
	r.s.cons.readings[c.ID] = &cp
	return true, nil
}
