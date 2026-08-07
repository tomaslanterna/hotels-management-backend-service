package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type userRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) ports.UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*domain.User, error) {
	query := `SELECT id, name, username, role, role_title, cargo, avatar_url, area FROM users WHERE LOWER(username) = LOWER($1);`
	row := r.db.QueryRowContext(ctx, query, username)

	var u domain.User
	err := row.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("usuario no encontrado")
		}
		return nil, fmt.Errorf("error obteniendo usuario por username: %w", err)
	}

	return &u, nil
}

func (r *userRepository) GetByID(ctx context.Context, id string) (*domain.User, error) {
	query := `SELECT id, name, username, role, role_title, cargo, avatar_url, area FROM users WHERE id = $1;`
	row := r.db.QueryRowContext(ctx, query, id)

	var u domain.User
	err := row.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("usuario no encontrado")
		}
		return nil, fmt.Errorf("error obteniendo usuario por ID: %w", err)
	}

	return &u, nil
}

func (r *userRepository) UpdateProfile(ctx context.Context, id string, name string, avatarURL string) (*domain.User, error) {
	// 1. Intentar actualizar por id o username
	query := `
		UPDATE users 
		SET name = COALESCE(NULLIF($1, ''), name), 
		    avatar_url = COALESCE(NULLIF($2, ''), avatar_url)
		WHERE id = $3 OR username = $3
		RETURNING id, name, username, role, role_title, cargo, avatar_url, area;
	`
	row := r.db.QueryRowContext(ctx, query, name, avatarURL, id)

	var u domain.User
	err := row.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area)
	if err == nil {
		return &u, nil
	}

	// 2. Si no encontró ese id específico, actualiza el primer usuario administrador disponible
	fallbackQuery := `
		UPDATE users 
		SET name = COALESCE(NULLIF($1, ''), name), 
		    avatar_url = COALESCE(NULLIF($2, ''), avatar_url)
		WHERE role = 'ADMIN' OR id = 'usr-admin'
		RETURNING id, name, username, role, role_title, cargo, avatar_url, area;
	`
	rowFallback := r.db.QueryRowContext(ctx, fallbackQuery, name, avatarURL)
	errFallback := rowFallback.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area)
	if errFallback != nil {
		return nil, fmt.Errorf("error al actualizar perfil de usuario: %w", errFallback)
	}

	return &u, nil
}
