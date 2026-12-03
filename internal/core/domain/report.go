package domain

import (
	"strings"
	"time"
)

// ReportSummary: KPIs del período. TotalIncidentsThisMonth se mantiene por
// compatibilidad y es igual a TotalIncidents (las órdenes del período pedido).
type ReportSummary struct {
	From                     *Date  `json:"from"`
	To                       *Date  `json:"to"`
	TotalIncidents           int    `json:"totalIncidents"`
	TotalIncidentsThisMonth  int    `json:"totalIncidentsThisMonth"`
	ResolvedCount            int    `json:"resolvedCount"`
	OpenCount                int    `json:"openCount"`
	AvgResolutionTimeMinutes int    `json:"avgResolutionTimeMinutes"` // 0 si no hay órdenes resueltas
	MostAffectedSector       string `json:"mostAffectedSector"`
	ResolutionSuccessRate    string `json:"resolutionSuccessRate"`
}

type RecurringIncident struct {
	ID                   string  `json:"id"`
	FailureTypeID        *string `json:"failureTypeId"`
	Rank                 int     `json:"rank"`
	Title                string  `json:"title"`
	Category             string  `json:"category"`
	Count                int     `json:"count"`
	Percentage           int     `json:"percentage"` // sobre el total de órdenes del período
	CommonLocation       string  `json:"commonLocation"`
	AvgResolutionMinutes int     `json:"avgResolutionMinutes"`
	HighlightColor       string  `json:"highlightColor"`
}

// ExportReportRequest: el período va en from/to o en dateRange (los mismos
// valores que timeframe). Los filtros en "ALL" o vacíos no filtran.
type ExportReportRequest struct {
	DateRange   string `json:"dateRange"`
	From        string `json:"from"`
	To          string `json:"to"`
	Location    string `json:"location"`
	FailureType string `json:"failureType"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	Format      string `json:"format"`
}

type SectorDistribution struct {
	SectorID   *string `json:"sectorId"`
	Sector     string  `json:"sector"`
	Count      int     `json:"count"`
	Percentage int     `json:"percentage"`
}

// ReportQuery es el período tal como llega: ?from=&to= (fechas locales,
// inclusive) o ?timeframe=today|week|month|quarter|year|all.
type ReportQuery struct {
	Timeframe, From, To string
}

// TimeRange es [From, To) en instantes; nil = sin límite.
type TimeRange struct {
	From, To         *time.Time
	FromDate, ToDate *Date
}

// ReportRange traduce el período a instantes con la zona horaria del hotel.
// Por defecto, los últimos 30 días.
func ReportRange(q ReportQuery, hotel Hotel, now time.Time) (TimeRange, error) {
	today := hotel.LocalDate(now)
	var from, to *Date
	if q.From != "" || q.To != "" {
		t := today
		if q.To != "" {
			d, err := ParseDate("to", q.To)
			if err != nil {
				return TimeRange{}, err
			}
			t = d
		}
		to = &t
		if q.From != "" {
			d, err := ParseDate("from", q.From)
			if err != nil {
				return TimeRange{}, err
			}
			if d > t {
				return TimeRange{}, FieldError("from", "from no puede ser posterior a to")
			}
			from = &d
		}
	} else {
		days := map[string]int{"": 30, "TODAY": 1, "WEEK": 7, "MONTH": 30, "QUARTER": 90, "YEAR": 365, "ALL": 0}
		n, ok := days[strings.ToUpper(strings.TrimSpace(q.Timeframe))]
		if !ok {
			return TimeRange{}, FieldError("timeframe", "período inválido: today, week, month, quarter, year o all")
		}
		if n > 0 {
			f, t := today.AddDays(-(n - 1)), today
			from, to = &f, &t
		}
	}
	r := TimeRange{FromDate: from, ToDate: to}
	loc := hotel.Location()
	midnight := func(d Date) *time.Time {
		t := d.Time()
		v := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		return &v
	}
	if from != nil {
		r.From = midnight(*from)
	}
	if to != nil {
		r.To = midnight(to.AddDays(1))
	}
	return r, nil
}

// OrderStats son los totales de órdenes del período.
type OrderStats struct {
	Total, Resolved, Open int
	AvgResolutionMinutes  *float64
}

type FailureTypeStat struct {
	FailureTypeID        *string
	Name                 string
	Count                int
	AvgResolutionMinutes *float64
	TopSector            string
}

type SectorStat struct {
	SectorID *string
	Name     string
	Count    int
}
