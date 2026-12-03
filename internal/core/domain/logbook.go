package domain

import (
	"strings"
	"time"
)

// LogbookEntry es una novedad del libro: qué pasó, dónde, y si quedó pendiente.
type LogbookEntry struct {
	ID             string       `json:"id"`
	SectorID       *string      `json:"sectorId"`
	Sector         *string      `json:"sector"`
	Place          *string      `json:"place"`    // detalle del lugar (ej. "Hab. 204")
	Location       string       `json:"location"` // "Sector - detalle", como en las órdenes
	Text           string       `json:"text"`
	OccurredAt     time.Time    `json:"occurredAt"`
	LocalDate      Date         `json:"localDate"`
	StartTime      *string      `json:"startTime"` // "HH:MM" en hora local
	EndTime        *string      `json:"endTime"`
	AuthorID       string       `json:"authorId"`
	AuthorName     string       `json:"authorName"`
	Pending        bool         `json:"pending"`
	PendingNote    *string      `json:"pendingNote"`
	ResolvedAt     *time.Time   `json:"resolvedAt"`
	ResolvedByID   *string      `json:"resolvedById"`
	ResolvedByName *string      `json:"resolvedByName"`
	ResolutionNote *string      `json:"resolutionNote"`
	CreatedAt      time.Time    `json:"createdAt"`
	Photos         []Attachment `json:"photos"`
}

// CreateLogbookEntryRequest: el sector va por sectorId o por nombre (sector).
type CreateLogbookEntryRequest struct {
	ID          string     `json:"id"`
	SectorID    *string    `json:"sectorId"`
	Sector      string     `json:"sector"`
	Place       *string    `json:"place"`
	Text        string     `json:"text"`
	OccurredAt  *time.Time `json:"occurredAt"`
	StartTime   *string    `json:"startTime"`
	EndTime     *string    `json:"endTime"`
	Pending     bool       `json:"pending"`
	PendingNote *string    `json:"pendingNote"`
}

type ResolveLogbookEntryRequest struct {
	Note *string `json:"note"`
}

type LogbookFilter struct {
	SectorID string
	Pending  *bool
	From, To *Date
}

type NewLogbookEntry struct {
	ID          string
	HotelID     string
	SectorID    *string
	Place       *string
	Text        string
	OccurredAt  time.Time
	LocalDate   Date
	StartTime   *string
	EndTime     *string
	AuthorID    string
	Pending     bool
	PendingNote *string
}

// ParseClock valida una hora "HH:MM" (también acepta "HH:MM:SS").
func ParseClock(field string, s *string) (*string, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			out := t.Format("15:04")
			return &out, nil
		}
	}
	return nil, FieldError(field, "hora inválida, usá el formato HH:MM")
}

// TrimOptional recorta el texto; vacío = nil. Devuelve error si supera max.
func TrimOptional(field string, s *string, max int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, nil
	}
	if len(v) > max {
		return nil, FieldError(field, "el texto es demasiado largo")
	}
	return &v, nil
}
