package domain

import (
	"encoding/base64"
	"strings"
	"time"
)

// PageQuery pide una página de un listado ordenado del más nuevo al más viejo.
// Cursor es el NextCursor de la página anterior (opaco para el cliente).
type PageQuery struct {
	Limit  int
	Cursor string
}

// Page es la respuesta de los listados paginados.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}

// Limit normaliza el límite pedido: def si es 0, y nunca más que max.
func (q PageQuery) LimitOr(def, max int) int {
	switch {
	case q.Limit <= 0:
		return def
	case q.Limit > max:
		return max
	}
	return q.Limit
}

// Cursor es la posición después de la cual sigue el listado: una clave de orden
// (fecha o nombre) y el id para desempatar.
type Cursor struct {
	Key string
	ID  string
}

func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.Key + "\x1f" + c.ID))
}

// TimeCursor arma el cursor de un listado ordenado por fecha.
func TimeCursor(t time.Time, id string) string {
	return Cursor{Key: t.UTC().Format(time.RFC3339Nano), ID: id}.Encode()
}

// DecodeCursor devuelve nil si s está vacío.
func DecodeCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, FieldError("before", "cursor inválido")
	}
	key, id, ok := strings.Cut(string(b), "\x1f")
	if !ok {
		return nil, FieldError("before", "cursor inválido")
	}
	return &Cursor{Key: key, ID: id}, nil
}

// Time interpreta la clave del cursor como fecha.
func (c *Cursor) Time() (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, c.Key)
	if err != nil {
		return time.Time{}, FieldError("before", "cursor inválido")
	}
	return t, nil
}

// Date es una fecha sin hora ("2026-12-02"), en la zona horaria del hotel.
type Date string

func DateOf(t time.Time) Date { return Date(t.Format(time.DateOnly)) }

func ParseDate(field, s string) (Date, error) {
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return "", FieldError(field, "fecha inválida, usá el formato AAAA-MM-DD")
	}
	return Date(s), nil
}

func (d Date) Time() time.Time {
	t, _ := time.Parse(time.DateOnly, string(d))
	return t
}

func (d Date) AddDays(n int) Date { return DateOf(d.Time().AddDate(0, 0, n)) }
