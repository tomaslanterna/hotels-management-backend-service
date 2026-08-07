package mock

import (
	"context"
	"errors"
	"sync"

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
