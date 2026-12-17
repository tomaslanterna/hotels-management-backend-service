package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
)

type scanner interface {
	Scan(dest ...any) error
}

// queryer lo cumplen *sql.DB y *sql.Tx.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// mapErr traduce errores de la base a errores de dominio. El detalle de la base
// nunca llega al cliente: los errores no traducidos terminan en un 500 genérico.
func mapErr(err error, notFound string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotFound(notFound)
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code {
		case "23505": // unique_violation
			return domain.Conflict("DUPLICATE", duplicateMessage(pqErr.Constraint))
		case "23503": // foreign_key_violation
			return domain.Validation("hace referencia a un registro que no existe")
		case "23514": // check_violation
			return domain.Validation("algún dato no cumple las reglas (" + pqErr.Constraint + ")")
		case "22P02": // invalid_text_representation (ej. uuid mal formado)
			return domain.NotFound(notFound)
		}
	}
	return err
}

func duplicateMessage(constraint string) string {
	switch {
	case strings.Contains(constraint, "kenfix_blocks_open_room"):
		return "la habitación ya tiene un bloqueo abierto"
	case strings.Contains(constraint, "kenfix_rooms"):
		return "la habitación ya está en el catálogo"
	case strings.Contains(constraint, "username"):
		return "ya existe un usuario con ese nombre de usuario"
	case strings.Contains(constraint, "slug"):
		return "ya existe un hotel con ese slug"
	case strings.Contains(constraint, "code"):
		return "ya existe un equipo con ese código"
	case strings.Contains(constraint, "name"):
		return "ya existe un registro con ese nombre"
	case strings.Contains(constraint, "local_date"):
		return "ya hay una lectura cargada para ese día"
	}
	return "el registro ya existe"
}

func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	if _, ok := domain.AsError(err); ok {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}

func nullStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func strPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

// inTx corre fn en una transacción.
func inTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// setBuilder arma la parte SET de un UPDATE con los campos presentes.
type setBuilder struct {
	sets []string
	args []any
}

func (b *setBuilder) add(col string, v any) {
	b.args = append(b.args, v)
	b.sets = append(b.sets, fmt.Sprintf("%s = $%d", col, len(b.args)))
}

func (b *setBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}
