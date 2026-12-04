package services

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// userService: gestión de usuarios de un hotel (solo ADMIN, siempre en su hotel).
type userService struct {
	users  ports.UserRepository
	hasher ports.PasswordHasher
}

func NewUserService(users ports.UserRepository, hasher ports.PasswordHasher) ports.UserService {
	return &userService{users: users, hasher: hasher}
}

func (s *userService) List(ctx context.Context, p domain.Principal, q domain.PageQuery) (domain.Page[domain.User], error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return domain.Page[domain.User]{}, err
	}
	return s.users.ListInHotel(ctx, p.HotelID, nil, false, q)
}

// ListTechnicians: los que pueden recibir una orden (para el selector de
// técnico). Solo técnicos de mantenimiento: los admins no se asignan.
func (s *userService) ListTechnicians(ctx context.Context, p domain.Principal) ([]domain.UserRef, error) {
	if err := p.RequireInHotel(domain.RoleAdmin, domain.RoleTechnician); err != nil {
		return nil, err
	}
	page, err := s.users.ListInHotel(ctx, p.HotelID, []domain.Role{domain.RoleTechnician}, true, domain.PageQuery{Limit: 500})
	if err != nil {
		return nil, err
	}
	refs := make([]domain.UserRef, 0, len(page.Items))
	for _, u := range page.Items {
		refs = append(refs, domain.UserRef{ID: u.ID, Name: u.Name, Role: u.Role, AvatarURL: u.AvatarURL})
	}
	return refs, nil
}

func (s *userService) Create(ctx context.Context, p domain.Principal, req domain.CreateUserRequest) (*domain.User, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	username := domain.NormalizeUsername(req.Username)
	name := strings.TrimSpace(req.Name)
	if err := domain.ValidateUsername(username); err != nil {
		return nil, err
	}
	if name == "" || len(name) > 255 {
		return nil, domain.FieldError("name", "el nombre es obligatorio")
	}
	if !req.Role.HotelRole() {
		return nil, domain.FieldError("role", "rol inválido: usá ADMIN, TECHNICIAN o APPLICANT")
	}
	if err := domain.ValidatePassword("password", req.Password); err != nil {
		return nil, err
	}
	if req.AvatarURL != "" {
		if err := validateAvatarURL(req.AvatarURL); err != nil {
			return nil, err
		}
	}
	hash, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}
	roleTitle, cargo := domain.DefaultRoleTexts(req.Role)
	nu := domain.NewUser{
		ID:                 uuid.NewString(),
		HotelID:            p.HotelID,
		Username:           username,
		PasswordHash:       hash,
		MustChangePassword: true, // la contraseña la eligió el administrador
		Name:               name,
		Role:               req.Role,
		RoleTitle:          orDefault(req.RoleTitle, roleTitle),
		Cargo:              orDefault(req.Cargo, cargo),
		AvatarURL:          orDefault(req.AvatarURL, domain.DefaultAvatar(username)),
		Area:               orDefault(req.Area, "Mantenimiento General"),
	}
	return s.users.Create(ctx, nu)
}

func (s *userService) Update(ctx context.Context, p domain.Principal, id string, req domain.UpdateUserRequest) (*domain.User, error) {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return nil, err
	}
	target, err := s.users.GetInHotel(ctx, p.HotelID, id)
	if err != nil {
		return nil, err
	}
	var patch domain.UserPatch
	if req.Username != "" {
		u := domain.NormalizeUsername(req.Username)
		if err := domain.ValidateUsername(u); err != nil {
			return nil, err
		}
		patch.Username = &u
	}
	if n := strings.TrimSpace(req.Name); n != "" {
		patch.Name = &n
	}
	if req.Role != "" {
		if !req.Role.HotelRole() {
			return nil, domain.FieldError("role", "rol inválido: usá ADMIN, TECHNICIAN o APPLICANT")
		}
		if target.ID == p.UserID && req.Role != target.Role {
			return nil, domain.Forbidden("no podés cambiar tu propio rol")
		}
		patch.Role = &req.Role
	}
	for _, f := range []struct {
		v   string
		dst **string
	}{{req.RoleTitle, &patch.RoleTitle}, {req.Cargo, &patch.Cargo}, {req.Area, &patch.Area}} {
		if v := strings.TrimSpace(f.v); v != "" {
			*f.dst = &v
		}
	}
	if req.AvatarURL != "" {
		if err := validateAvatarURL(req.AvatarURL); err != nil {
			return nil, err
		}
		patch.AvatarURL = &req.AvatarURL
	}
	if req.Active != nil {
		if target.ID == p.UserID && !*req.Active {
			return nil, domain.Forbidden("no podés desactivar tu propio usuario")
		}
		patch.Active = req.Active
	}
	if req.Password != "" {
		if err := domain.ValidatePassword("password", req.Password); err != nil {
			return nil, err
		}
		hash, err := s.hasher.Hash(req.Password)
		if err != nil {
			return nil, err
		}
		must := target.ID != p.UserID
		patch.PasswordHash, patch.MustChangePassword = &hash, &must
	}
	return s.users.Update(ctx, p.HotelID, id, patch)
}

// Deactivate reemplaza al borrado: el usuario tiene órdenes, controles y
// novedades a su nombre, así que se desactiva (no puede entrar más).
func (s *userService) Deactivate(ctx context.Context, p domain.Principal, id string) error {
	if err := p.RequireInHotel(domain.RoleAdmin); err != nil {
		return err
	}
	if id == p.UserID {
		return domain.Forbidden("no podés desactivar tu propio usuario")
	}
	no := false
	_, err := s.users.Update(ctx, p.HotelID, id, domain.UserPatch{Active: &no})
	return err
}

func orDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}
