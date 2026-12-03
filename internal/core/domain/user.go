package domain

import (
	"fmt"
	"strings"
	"time"
)

type User struct {
	ID                 string    `json:"id"`
	HotelID            *string   `json:"hotelId"`
	Name               string    `json:"name"`
	Username           string    `json:"username"`
	Role               Role      `json:"role"`
	RoleTitle          string    `json:"roleTitle"`
	Cargo              string    `json:"cargo"`
	AvatarURL          string    `json:"avatarUrl"`
	Area               string    `json:"area"`
	Active             bool      `json:"active"`
	MustChangePassword bool      `json:"mustChangePassword"`
	CreatedAt          time.Time `json:"createdAt"`
}

// InHotel indica si el usuario pertenece al hotel.
func (u User) InHotel(hotelID string) bool { return u.HotelID != nil && *u.HotelID == hotelID }

// UserCredentials es el usuario con su hash, solo para el login.
type UserCredentials struct {
	User
	PasswordHash string
}

// UserRef es la versión mínima de un usuario (técnicos para asignar, autores).
type UserRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      Role   `json:"role"`
	AvatarURL string `json:"avatarUrl"`
}

// MeResponse es la respuesta de GET /v1/auth/me: el usuario y su hotel.
type MeResponse struct {
	User
	Hotel *HotelSummary `json:"hotel"`
}

type UpdateProfileRequest struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

type CreateUserRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	Role      Role   `json:"role"`
	RoleTitle string `json:"roleTitle,omitempty"`
	Cargo     string `json:"cargo,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Area      string `json:"area,omitempty"`
}

// UpdateUserRequest: los campos vacíos no se modifican. Password, si viene,
// resetea la contraseña y obliga a cambiarla en el próximo login.
type UpdateUserRequest struct {
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Name      string `json:"name,omitempty"`
	Role      Role   `json:"role,omitempty"`
	RoleTitle string `json:"roleTitle,omitempty"`
	Cargo     string `json:"cargo,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Area      string `json:"area,omitempty"`
	Active    *bool  `json:"active,omitempty"`
}

// NewUser es lo que se guarda al crear un usuario.
type NewUser struct {
	ID                 string
	HotelID            string
	Username           string
	PasswordHash       string
	MustChangePassword bool
	Name               string
	Role               Role
	RoleTitle          string
	Cargo              string
	AvatarURL          string
	Area               string
}

// UserPatch: nil = no cambia.
type UserPatch struct {
	Username           *string
	Name               *string
	Role               *Role
	RoleTitle          *string
	Cargo              *string
	AvatarURL          *string
	Area               *string
	Active             *bool
	PasswordHash       *string
	MustChangePassword *bool
}

type CreateUserResponse struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Message string `json:"message"`
	User    User   `json:"user"`
}

type GenericResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// NormalizeUsername: sin espacios y en minúsculas (el login no distingue mayúsculas).
func NormalizeUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func ValidateUsername(s string) error {
	if len(s) < 3 || len(s) > 100 {
		return FieldError("username", "el usuario debe tener entre 3 y 100 caracteres")
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return FieldError("username", "el usuario solo puede tener letras, números, punto, guion y guion bajo")
		}
	}
	return nil
}

// DefaultRoleTexts completa título y cargo según el rol, como hacía la versión anterior.
func DefaultRoleTexts(role Role) (roleTitle, cargo string) {
	switch role {
	case RoleAdmin:
		return "Administrador de Mantenimiento", "Jefe de Mantenimiento"
	case RoleTechnician:
		return "Técnico de Mantenimiento", "Técnico de Mantenimiento"
	default:
		return "Personal de Sector / Habitación", "Gobernanta / Personal de Piso"
	}
}

func DefaultAvatar(username string) string {
	return fmt.Sprintf("https://api.dicebear.com/7.x/avataaars/svg?seed=%s", username)
}
