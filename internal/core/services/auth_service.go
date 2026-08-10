package services

import (
	"context"
	"errors"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type authService struct {
	userRepo ports.UserRepository
}

func NewAuthService(userRepo ports.UserRepository) ports.AuthService {
	return &authService{
		userRepo: userRepo,
	}
}

func (s *authService) Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
	if req.Username == "" || req.Password == "" {
		return nil, errors.New("debe proporcionar usuario y contraseña")
	}

	user, err := s.userRepo.GetByUsername(ctx, req.Username)
	if err != nil {
		// Fallback para mock si se ingresan credenciales genéricas
		user = &domain.User{
			ID:        "usr-1",
			Name:      "Roberto Gómez",
			Username:  req.Username,
			Role:      "ADMIN",
			RoleTitle: "Administrador de Mantenimiento",
			Cargo:     "Jefe de Mantenimiento",
			AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Felix",
			Area:      "Mantenimiento General",
		}
	}

	token := "mock-jwt-token-sigema-123456"

	return &domain.LoginResponse{
		Token: token,
		User:  *user,
	}, nil
}

func (s *authService) GetAuthenticatedUser(ctx context.Context, userID string) (*domain.User, error) {
	if userID == "" {
		userID = "usr-1"
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		// Fallback si no lo encuentra
		return &domain.User{
			ID:        "usr-1",
			Name:      "Roberto Gómez",
			Username:  "admin",
			Role:      "ADMIN",
			RoleTitle: "Administrador de Mantenimiento",
			Cargo:     "Jefe de Mantenimiento",
			AvatarURL: "https://api.dicebear.com/7.x/avataaars/svg?seed=Felix",
			Area:      "Mantenimiento General",
		}, nil
	}

	return user, nil
}

func (s *authService) UpdateProfile(ctx context.Context, userID string, req domain.UpdateProfileRequest) (*domain.GenericResponse, error) {
	if userID == "" {
		userID = "usr-1"
	}

	_, err := s.userRepo.UpdateProfile(ctx, userID, req.Name, req.AvatarURL)
	if err != nil {
		return nil, err
	}

	return &domain.GenericResponse{
		Status:  "success",
		Message: "Perfil actualizado correctamente",
	}, nil
}

func (s *authService) CreateUser(ctx context.Context, req domain.CreateUserRequest) (*domain.CreateUserResponse, error) {
	if req.Username == "" || req.Name == "" || req.Role == "" {
		return nil, errors.New("los campos username, name y role son obligatorios")
	}

	user, err := s.userRepo.Create(ctx, req)
	if err != nil {
		return nil, err
	}

	return &domain.CreateUserResponse{
		Status:  "success",
		ID:      user.ID,
		Message: "Usuario creado exitosamente",
		User:    *user,
	}, nil
}

func (s *authService) GetUsers(ctx context.Context) ([]domain.User, error) {
	return s.userRepo.GetAll(ctx)
}

