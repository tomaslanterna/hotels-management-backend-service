package services

import (
	"context"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type authService struct {
	users  ports.UserRepository
	hotels ports.HotelRepository
	hasher ports.PasswordHasher
	tokens ports.TokenService
}

func NewAuthService(users ports.UserRepository, hotels ports.HotelRepository, hasher ports.PasswordHasher, tokens ports.TokenService) ports.AuthService {
	return &authService{users: users, hotels: hotels, hasher: hasher, tokens: tokens}
}

var errBadCredentials = domain.Unauthorized("INVALID_CREDENTIALS", "usuario o contraseña incorrectos")

func (s *authService) Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		return nil, domain.Validation("ingresá usuario y contraseña")
	}
	creds, err := s.users.FindForLogin(ctx, username)
	if err != nil && !domain.IsKind(err, domain.KindNotFound) {
		return nil, err
	}
	if creds == nil {
		s.hasher.Compare("", req.Password) // mismo tiempo de respuesta que un usuario existente
		return nil, errBadCredentials
	}
	if !s.hasher.Compare(creds.PasswordHash, req.Password) || !creds.Active {
		return nil, errBadCredentials
	}
	if err := s.checkHotelActive(ctx, creds.User); err != nil {
		return nil, err
	}
	return s.session(creds.User)
}

func (s *authService) session(u domain.User) (*domain.LoginResponse, error) {
	claims := domain.TokenClaims{UserID: u.ID, Role: u.Role, MustChangePassword: u.MustChangePassword}
	if u.HotelID != nil {
		claims.HotelID = *u.HotelID
	}
	token, exp, err := s.tokens.Issue(claims)
	if err != nil {
		return nil, err
	}
	return &domain.LoginResponse{Token: token, ExpiresAt: exp, MustChangePassword: u.MustChangePassword, User: u}, nil
}

func (s *authService) checkHotelActive(ctx context.Context, u domain.User) error {
	if u.HotelID == nil {
		return nil
	}
	h, err := s.hotels.GetByID(ctx, *u.HotelID)
	if err != nil {
		if domain.IsKind(err, domain.KindNotFound) {
			return errBadCredentials
		}
		return err
	}
	if !h.Active {
		return domain.Unauthorized("HOTEL_INACTIVE", "el hotel está desactivado")
	}
	return nil
}

func (s *authService) Authenticate(ctx context.Context, token, hotelOverride string) (domain.Principal, error) {
	if token == "" {
		return domain.Principal{}, domain.Unauthorized("TOKEN_MISSING", "falta el token de sesión")
	}
	claims, err := s.tokens.Parse(token)
	if err != nil {
		return domain.Principal{}, err
	}
	creds, err := s.users.GetByID(ctx, claims.UserID)
	if err != nil {
		if domain.IsKind(err, domain.KindNotFound) {
			return domain.Principal{}, domain.Unauthorized("TOKEN_INVALID", "sesión inválida")
		}
		return domain.Principal{}, err
	}
	u := creds.User
	if !u.Active {
		return domain.Principal{}, domain.Unauthorized("USER_INACTIVE", "el usuario está desactivado")
	}
	// El hotel y el rol salen de la base (no del token): un cambio de rol o de
	// hotel aplica en el próximo request.
	if err := s.checkHotelActive(ctx, u); err != nil {
		return domain.Principal{}, err
	}
	p := domain.Principal{UserID: u.ID, Role: u.Role, MustChangePassword: u.MustChangePassword}
	if u.HotelID != nil {
		p.HotelID = *u.HotelID
	}
	if hotelOverride = strings.TrimSpace(hotelOverride); hotelOverride != "" && u.Role == domain.RoleSuperAdmin {
		h, err := s.hotels.GetByID(ctx, hotelOverride)
		if err != nil {
			if domain.IsKind(err, domain.KindNotFound) {
				return domain.Principal{}, domain.NotFound("hotel no encontrado")
			}
			return domain.Principal{}, err
		}
		p.HotelID = h.ID
	}
	return p, nil
}

func (s *authService) Me(ctx context.Context, p domain.Principal) (*domain.MeResponse, error) {
	creds, err := s.users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	resp := &domain.MeResponse{User: creds.User}
	if p.HotelID != "" {
		h, err := s.hotels.GetByID(ctx, p.HotelID)
		if err != nil {
			return nil, err
		}
		sum := h.Summary()
		resp.Hotel = &sum
	}
	return resp, nil
}

func (s *authService) ChangePassword(ctx context.Context, p domain.Principal, req domain.ChangePasswordRequest) (*domain.LoginResponse, error) {
	if req.CurrentPassword == "" {
		return nil, domain.FieldError("currentPassword", "ingresá tu contraseña actual")
	}
	if err := domain.ValidatePassword("newPassword", req.NewPassword); err != nil {
		return nil, err
	}
	if req.NewPassword == req.CurrentPassword {
		return nil, domain.FieldError("newPassword", "la contraseña nueva tiene que ser distinta de la actual")
	}
	creds, err := s.users.GetByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if !s.hasher.Compare(creds.PasswordHash, req.CurrentPassword) {
		return nil, &domain.Error{Kind: domain.KindValidation, Field: "currentPassword", Code: "INVALID_CURRENT_PASSWORD", Message: "la contraseña actual no es correcta"}
	}
	hash, err := s.hasher.Hash(req.NewPassword)
	if err != nil {
		return nil, err
	}
	no := false
	u, err := s.users.UpdateSelf(ctx, p.UserID, domain.UserPatch{PasswordHash: &hash, MustChangePassword: &no})
	if err != nil {
		return nil, err
	}
	return s.session(*u)
}

func (s *authService) UpdateProfile(ctx context.Context, p domain.Principal, req domain.UpdateProfileRequest) (*domain.User, error) {
	var patch domain.UserPatch
	if name := strings.TrimSpace(req.Name); name != "" {
		if len(name) > 255 {
			return nil, domain.FieldError("name", "el nombre es demasiado largo")
		}
		patch.Name = &name
	}
	if avatar := strings.TrimSpace(req.AvatarURL); avatar != "" {
		if err := validateAvatarURL(avatar); err != nil {
			return nil, err
		}
		patch.AvatarURL = &avatar
	}
	return s.users.UpdateSelf(ctx, p.UserID, patch)
}

func validateAvatarURL(u string) error {
	if len(u) > 2048 || !(strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")) {
		return domain.FieldError("avatarUrl", "la URL del avatar tiene que empezar con https://")
	}
	return nil
}
