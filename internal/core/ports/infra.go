package ports

import (
	"context"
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

// Clock da la hora actual (se reemplaza en los tests).
type Clock func() time.Time

// FileStorage guarda archivos (fotos) fuera de la base.
type FileStorage interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	// SignedURL devuelve una URL de lectura que vence después de ttl.
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// PushSender envía avisos push (FCM).
type PushSender interface {
	Send(ctx context.Context, msg domain.PushMessage) error
}
