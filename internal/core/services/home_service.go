package services

import (
	"context"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// homeLatestEntries es cuántas novedades muestra Inicio.
const homeLatestEntries = 3

type HomeDeps struct {
	Hotels      ports.HotelRepository
	Controls    ports.ControlRepository
	Consumption ports.ConsumptionRepository
	Orders      ports.OrderRepository
	Logbook     ports.LogbookRepository
	// Kenfix es opcional: sin él, Inicio no trae el resumen de Ken-Fix.
	Kenfix ports.KenfixService
	Clock  ports.Clock
}

// homeService arma la pantalla de Inicio con datos del día del hotel.
type homeService struct {
	d HomeDeps
}

func NewHomeService(d HomeDeps) ports.HomeService {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &homeService{d: d}
}

func (s *homeService) Today(ctx context.Context, p domain.Principal) (*domain.HomeToday, error) {
	if err := p.RequireHotel(); err != nil {
		return nil, err
	}
	hotel, err := s.d.Hotels.GetByID(ctx, p.HotelID)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock()
	local := now.In(hotel.Location())
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, hotel.Location())
	dayEnd := dayStart.AddDate(0, 0, 1)
	today := hotel.LocalDate(now)
	out := &domain.HomeToday{Date: today, Hotel: hotel.Summary()}

	applicant := ""
	if p.Role == domain.RoleApplicant {
		applicant = p.UserID
	}
	if out.Orders, err = s.d.Orders.Counts(ctx, p.HotelID, p.UserID, applicant, dayStart, dayEnd); err != nil {
		return nil, err
	}
	if !p.IsStaff() {
		return out, nil
	}
	if out.Routines, err = s.routines(ctx, p.HotelID, today); err != nil {
		return nil, err
	}
	if out.Consumption, err = s.consumption(ctx, p.HotelID, today); err != nil {
		return nil, err
	}
	if out.Alerts, err = s.alerts(ctx, p.HotelID); err != nil {
		return nil, err
	}
	if out.Logbook, err = s.logbook(ctx, p.HotelID); err != nil {
		return nil, err
	}
	if s.d.Kenfix != nil {
		if out.Kenfix, err = s.d.Kenfix.Home(ctx, *hotel); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *homeService) routines(ctx context.Context, hotelID string, today domain.Date) (*domain.HomeRoutines, error) {
	templates, err := s.d.Controls.ListTemplates(ctx, hotelID, "", false)
	if err != nil {
		return nil, err
	}
	runs, err := s.d.Controls.ListRuns(ctx, hotelID, domain.ControlRunFilter{From: &today, To: &today}, domain.PageQuery{Limit: 200})
	if err != nil {
		return nil, err
	}
	// el primer control de cada plantilla y turno (la lista viene del más nuevo al más viejo)
	type slot struct{ template, shift string }
	first := map[slot]domain.ControlRun{}
	for _, r := range runs.Items {
		first[slot{r.TemplateID, string(r.Shift)}] = r
	}
	out := &domain.HomeRoutines{Items: []domain.RoutineStatus{}}
	for _, t := range templates {
		for _, sh := range t.ExpectedShifts {
			st := domain.RoutineStatus{Type: t.Type, TemplateID: t.ID, TemplateName: t.Name, Shift: sh}
			if r, ok := first[slot{t.ID, string(sh)}]; ok {
				id, at, by := r.ID, r.PerformedAt, r.OperatorName
				st.Done, st.RunID, st.DoneAt, st.DoneBy = true, &id, &at, &by
				out.Done++
			}
			out.Expected++
			out.Items = append(out.Items, st)
		}
	}
	return out, nil
}

func (s *homeService) consumption(ctx context.Context, hotelID string, today domain.Date) (*domain.HomeConsumption, error) {
	list, err := s.d.Consumption.List(ctx, hotelID, today, today)
	if err != nil {
		return nil, err
	}
	out := &domain.HomeConsumption{}
	if len(list) > 0 {
		c := list[0]
		out.Done, out.ReadingID, out.DoneAt, out.DoneBy = true, &c.ID, &c.RecordedAt, &c.RecordedByName
	}
	return out, nil
}

func (s *homeService) alerts(ctx context.Context, hotelID string) (*domain.HomeAlerts, error) {
	out := &domain.HomeAlerts{OutOfRange: []domain.HomeAlert{}, Down: []domain.HomeAlert{}}
	for _, t := range domain.ControlTypes {
		run, err := s.d.Controls.LatestRun(ctx, hotelID, t)
		if err != nil {
			return nil, err
		}
		if run == nil {
			continue
		}
		for _, v := range run.Values {
			a := domain.HomeAlert{
				RunID: run.ID, Type: run.Type, PerformedAt: run.PerformedAt, ItemID: v.ItemID, Key: v.Key, Section: v.Section,
				Label: v.Label, State: v.State, Number: v.Number, Unit: v.Unit, NormalMin: v.NormalMin, NormalMax: v.NormalMax,
			}
			if v.OutOfRange {
				out.OutOfRange = append(out.OutOfRange, a)
			}
			if v.State != nil && run.Type.Alerts(*v.State) {
				out.Down = append(out.Down, a)
			}
		}
	}
	return out, nil
}

func (s *homeService) logbook(ctx context.Context, hotelID string) (*domain.HomeLogbook, error) {
	pending, err := s.d.Logbook.CountPending(ctx, hotelID)
	if err != nil {
		return nil, err
	}
	page, err := s.d.Logbook.List(ctx, hotelID, domain.LogbookFilter{}, domain.PageQuery{Limit: homeLatestEntries})
	if err != nil {
		return nil, err
	}
	return &domain.HomeLogbook{Pending: pending, Latest: page.Items}, nil
}
