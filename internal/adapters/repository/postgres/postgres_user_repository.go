package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
	if err != nil {
		return nil, fmt.Errorf("error al actualizar perfil de usuario: %w", err)
	}

	return &u, nil
}

func (r *userRepository) Create(ctx context.Context, req domain.CreateUserRequest) (*domain.User, error) {
	// Verificar si el nombre de usuario ya existe
	var count int
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE LOWER(username) = LOWER($1);`, req.Username).Scan(&count)
	if count > 0 {
		return nil, fmt.Errorf("el usuario '%s' ya existe", req.Username)
	}

	id := fmt.Sprintf("usr-%d", time.Now().UnixNano()/1e6)

	roleTitle := req.RoleTitle
	if roleTitle == "" {
		switch req.Role {
		case "ADMIN":
			roleTitle = "Administrador de Mantenimiento"
		case "TECHNICIAN":
			roleTitle = "Técnico de Mantenimiento"
		default:
			roleTitle = "Personal de Sector / Habitación"
		}
	}

	cargo := req.Cargo
	if cargo == "" {
		switch req.Role {
		case "ADMIN":
			cargo = "Jefe de Mantenimiento"
		case "TECHNICIAN":
			cargo = "Técnico de Mantenimiento"
		default:
			cargo = "Gobernanta / Personal de Piso"
		}
	}

	avatarURL := req.AvatarURL
	if avatarURL == "" {
		avatarURL = fmt.Sprintf("https://api.dicebear.com/7.x/avataaars/svg?seed=%s", req.Username)
	}

	area := req.Area
	if area == "" {
		area = "Mantenimiento General"
	}

	query := `
		INSERT INTO users (id, name, username, role, role_title, cargo, avatar_url, area)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, name, username, role, role_title, cargo, avatar_url, area;
	`
	row := r.db.QueryRowContext(ctx, query, id, req.Name, req.Username, req.Role, roleTitle, cargo, avatarURL, area)

	var u domain.User
	if err := row.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area); err != nil {
		return nil, fmt.Errorf("error al insertar usuario en PostgreSQL: %w", err)
	}

	return &u, nil
}

func (r *userRepository) UpdateUser(ctx context.Context, id string, req domain.CreateUserRequest) (*domain.User, error) {
	existing, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Username != "" {
		existing.Username = req.Username
	}
	if req.Role != "" {
		existing.Role = req.Role
	}
	if req.RoleTitle != "" {
		existing.RoleTitle = req.RoleTitle
	}
	if req.Cargo != "" {
		existing.Cargo = req.Cargo
	}
	if req.Area != "" {
		existing.Area = req.Area
	}
	if req.AvatarURL != "" {
		existing.AvatarURL = req.AvatarURL
	}

	query := `
		UPDATE users
		SET name = $1, username = $2, role = $3, role_title = $4, cargo = $5, area = $6, avatar_url = $7
		WHERE id = $8
		RETURNING id, name, username, role, role_title, cargo, avatar_url, area;
	`
	row := r.db.QueryRowContext(ctx, query, existing.Name, existing.Username, existing.Role, existing.RoleTitle, existing.Cargo, existing.Area, existing.AvatarURL, id)

	var u domain.User
	if err := row.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area); err != nil {
		return nil, fmt.Errorf("error al actualizar usuario en PostgreSQL: %w", err)
	}

	return &u, nil
}

func (r *userRepository) DeleteUser(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1;`, id)
	if err != nil {
		return fmt.Errorf("error al eliminar usuario en PostgreSQL: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("error verificando filas eliminadas: %w", err)
	}
	if rows == 0 {
		return errors.New("usuario no encontrado")
	}
	return nil
}

func (r *userRepository) GetAll(ctx context.Context) ([]domain.User, error) {
	query := `SELECT id, name, username, role, role_title, cargo, avatar_url, area FROM users ORDER BY name ASC;`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error al consultar usuarios: %w", err)
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Username, &u.Role, &u.RoleTitle, &u.Cargo, &u.AvatarURL, &u.Area); err == nil {
			users = append(users, u)
		}
	}

	return users, nil
}

