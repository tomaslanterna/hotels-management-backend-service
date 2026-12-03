package domain

import (
	"regexp"
	"strings"
	"time"
)

type Hotel struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	City       *string   `json:"city"`
	TotalRooms int       `json:"totalRooms"`
	Timezone   string    `json:"timezone"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Location devuelve la zona horaria del hotel (UTC si no es válida).
func (h Hotel) Location() *time.Location {
	if loc, err := time.LoadLocation(h.Timezone); err == nil {
		return loc
	}
	return time.UTC
}

// LocalDate es la fecha del día de t en la zona horaria del hotel.
func (h Hotel) LocalDate(t time.Time) Date { return DateOf(t.In(h.Location())) }

// HotelSummary es la versión corta que acompaña al usuario en /auth/me.
type HotelSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	TotalRooms int    `json:"totalRooms"`
	Timezone   string `json:"timezone"`
}

func (h Hotel) Summary() HotelSummary {
	return HotelSummary{ID: h.ID, Name: h.Name, Slug: h.Slug, TotalRooms: h.TotalRooms, Timezone: h.Timezone}
}

type CreateHotelRequest struct {
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	City       *string `json:"city"`
	TotalRooms int     `json:"totalRooms"`
	Timezone   string  `json:"timezone"`
}

type UpdateHotelRequest struct {
	Name       *string `json:"name"`
	City       *string `json:"city"`
	TotalRooms *int    `json:"totalRooms"`
	Timezone   *string `json:"timezone"`
	Active     *bool   `json:"active"`
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (r *CreateHotelRequest) Normalize() error {
	r.Name = strings.TrimSpace(r.Name)
	r.Slug = strings.TrimSpace(strings.ToLower(r.Slug))
	if r.Timezone == "" {
		r.Timezone = "America/Montevideo"
	}
	switch {
	case r.Name == "":
		return FieldError("name", "el nombre es obligatorio")
	case !slugRe.MatchString(r.Slug):
		return FieldError("slug", "el slug solo puede tener minúsculas, números y guiones")
	case r.TotalRooms <= 0:
		return FieldError("totalRooms", "la cantidad de habitaciones tiene que ser mayor que 0")
	}
	return validateTimezone(r.Timezone)
}

func (r *UpdateHotelRequest) Validate() error {
	if r.Name != nil && strings.TrimSpace(*r.Name) == "" {
		return FieldError("name", "el nombre es obligatorio")
	}
	if r.TotalRooms != nil && *r.TotalRooms <= 0 {
		return FieldError("totalRooms", "la cantidad de habitaciones tiene que ser mayor que 0")
	}
	if r.Timezone != nil {
		return validateTimezone(*r.Timezone)
	}
	return nil
}

func validateTimezone(tz string) error {
	if _, err := time.LoadLocation(tz); err != nil || tz == "" || tz == "Local" {
		return FieldError("timezone", "zona horaria inválida (ej. America/Montevideo)")
	}
	return nil
}
