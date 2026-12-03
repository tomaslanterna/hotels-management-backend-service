package domain

import "time"

type Role string

const (
	RoleSuperAdmin Role = "SUPERADMIN"
	RoleAdmin      Role = "ADMIN"
	RoleTechnician Role = "TECHNICIAN"
	RoleApplicant  Role = "APPLICANT"
)

func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleAdmin, RoleTechnician, RoleApplicant:
		return true
	}
	return false
}

// HotelRole indica si es un rol que pertenece a un hotel (todos menos SUPERADMIN).
func (r Role) HotelRole() bool { return r.Valid() && r != RoleSuperAdmin }

// Principal es quién hace el pedido. Sale del token y se confirma contra la base
// en cada request. HotelID es el hotel sobre el que actúa: el suyo, o el que eligió
// un SUPERADMIN con el header X-Hotel-Id (vacío si no eligió ninguno).
type Principal struct {
	UserID             string
	HotelID            string
	Role               Role
	MustChangePassword bool
}

// Has indica si el usuario tiene alguno de los roles. SUPERADMIN tiene los
// permisos de ADMIN (sobre el hotel que eligió).
func (p Principal) Has(roles ...Role) bool {
	for _, r := range roles {
		if p.Role == r || (r == RoleAdmin && p.Role == RoleSuperAdmin) {
			return true
		}
	}
	return false
}

// IsStaff: técnicos y administradores (los que usan los módulos de planta).
func (p Principal) IsStaff() bool { return p.Has(RoleAdmin, RoleTechnician) }

// Require devuelve 403 si el usuario no tiene ninguno de los roles.
func (p Principal) Require(roles ...Role) error {
	if !p.Has(roles...) {
		return Forbidden("no tenés permisos para esta acción")
	}
	return nil
}

// RequireHotel valida que haya un hotel elegido (un SUPERADMIN tiene que mandar X-Hotel-Id).
func (p Principal) RequireHotel() error {
	if p.HotelID == "" {
		return &Error{Kind: KindValidation, Code: "HOTEL_REQUIRED", Message: "elegí un hotel con el header X-Hotel-Id"}
	}
	return nil
}

// RequireInHotel combina RequireHotel y Require.
func (p Principal) RequireInHotel(roles ...Role) error {
	if err := p.Require(roles...); err != nil {
		return err
	}
	return p.RequireHotel()
}

// TokenClaims son los datos que viajan firmados en el JWT.
type TokenClaims struct {
	UserID             string
	HotelID            string
	Role               Role
	MustChangePassword bool
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token              string    `json:"token"`
	ExpiresAt          time.Time `json:"expiresAt"`
	MustChangePassword bool      `json:"mustChangePassword"`
	User               User      `json:"user"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// ValidatePassword aplica la política de contraseñas.
func ValidatePassword(field, pwd string) error {
	if len(pwd) < 8 {
		return FieldError(field, "la contraseña debe tener al menos 8 caracteres")
	}
	if len(pwd) > 72 {
		return FieldError(field, "la contraseña no puede tener más de 72 caracteres")
	}
	return nil
}
