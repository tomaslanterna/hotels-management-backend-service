package mock

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type userRepository struct {
	mu    sync.RWMutex
	users map[string]*domain.User
}

func NewUserRepository() ports.UserRepository {
	return &userRepository{
		users: map[string]*domain.User{
			"colaborador": {
				ID:        "usr-colaborador",
				Name:      "Ana López",
				Username:  "colaborador",
				Role:      "APPLICANT",
				RoleTitle: "Personal de Sector / Habitación",
				Cargo:     "Gobernanta / Personal de Piso",
				AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Aneka",
				Area:      "Habitaciones & Pisos",
			},
			"tecnico": {
				ID:        "usr-tecnico",
				Name:      "Carlos Gómez",
				Username:  "tecnico",
				Role:      "TECHNICIAN",
				RoleTitle: "Técnico de Mantenimiento",
				Cargo:     "Técnico de Mantenimiento",
				AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Felix",
				Area:      "Mantenimiento & Reparaciones",
			},
			"admin": {
				ID:        "usr-admin",
				Name:      "Juan Pérez",
				Username:  "admin",
				Role:      "ADMIN",
				RoleTitle: "Administrador de Mantenimiento",
				Cargo:     "Jefe de Mantenimiento",
				AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Jasper",
				Area:      "Administración General",
			},
		},
	}
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	user, ok := r.users[username]
	if !ok {
		return nil, errors.New("usuario no encontrado")
	}
	return user, nil
}

func (r *userRepository) GetByID(ctx context.Context, id string) (*domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, user := range r.users {
		if user.ID == id {
			return user, nil
		}
	}
	return nil, errors.New("usuario no encontrado")
}

func (r *userRepository) UpdateProfile(ctx context.Context, id string, name string, avatarURL string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, user := range r.users {
		if user.ID == id || user.Username == id {
			if name != "" {
				user.Name = name
			}
			if avatarURL != "" {
				user.AvatarURL = avatarURL
			}
			return user, nil
		}
	}

	// Fallback si no lo encuentra por ID
	for _, user := range r.users {
		if name != "" {
			user.Name = name
		}
		if avatarURL != "" {
			user.AvatarURL = avatarURL
		}
		return user, nil
	}

	return nil, errors.New("usuario no encontrado")
}

func (r *userRepository) Create(ctx context.Context, req domain.CreateUserRequest) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, u := range r.users {
		if u.Username == req.Username {
			return nil, errors.New("el usuario ya existe")
		}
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

	u := &domain.User{
		ID:        id,
		Name:      req.Name,
		Username:  req.Username,
		Role:      req.Role,
		RoleTitle: roleTitle,
		Cargo:     cargo,
		AvatarURL: avatarURL,
		Area:      area,
	}

	r.users[req.Username] = u
	return u, nil
}

func (r *userRepository) UpdateUser(ctx context.Context, id string, req domain.CreateUserRequest) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var targetKey string
	var targetUser *domain.User

	for key, u := range r.users {
		if u.ID == id || u.Username == id {
			targetKey = key
			targetUser = u
			break
		}
	}

	if targetUser == nil {
		return nil, errors.New("usuario no encontrado")
	}

	if req.Name != "" {
		targetUser.Name = req.Name
	}
	if req.Role != "" {
		targetUser.Role = req.Role
	}
	if req.RoleTitle != "" {
		targetUser.RoleTitle = req.RoleTitle
	}
	if req.Cargo != "" {
		targetUser.Cargo = req.Cargo
	}
	if req.Area != "" {
		targetUser.Area = req.Area
	}
	if req.AvatarURL != "" {
		targetUser.AvatarURL = req.AvatarURL
	}
	if req.Username != "" && req.Username != targetUser.Username {
		delete(r.users, targetKey)
		targetUser.Username = req.Username
		r.users[req.Username] = targetUser
	}

	return targetUser, nil
}

func (r *userRepository) DeleteUser(ctx context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for key, u := range r.users {
		if u.ID == id || u.Username == id {
			delete(r.users, key)
			return nil
		}
	}

	return errors.New("usuario no encontrado")
}

func (r *userRepository) GetAll(ctx context.Context) ([]domain.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var list []domain.User
	for _, u := range r.users {
		list = append(list, *u)
	}
	return list, nil
}

