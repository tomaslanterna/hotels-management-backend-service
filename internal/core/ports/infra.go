package ports

import (
	"time"

	"hotels-management-backend-service/internal/core/domain"
)

// PasswordHasher guarda y compara contraseñas (bcrypt).
type PasswordHasher interface {
	Hash(password string) (string, error)
	// Compare devuelve false también si hash está vacío (tarda lo mismo).
	Compare(hash, password string) bool
}

// TokenService firma y valida los tokens de sesión (JWT).
type TokenService interface {
	Issue(c domain.TokenClaims) (token string, expiresAt time.Time, err error)
	// Parse devuelve domain.Unauthorized si el token es inválido o venció.
	Parse(token string) (domain.TokenClaims, error)
}
