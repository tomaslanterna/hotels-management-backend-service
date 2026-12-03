package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type ctxKey int

const (
	principalKey ctxKey = iota
	fieldsKey
)

// requestFields son los datos que se agregan a cada línea de log del request.
// El middleware de auth completa usuario y hotel cuando los conoce.
type requestFields struct {
	RequestID string
	UserID    string
	HotelID   string
}

func fieldsFrom(ctx context.Context) *requestFields {
	f, _ := ctx.Value(fieldsKey).(*requestFields)
	return f
}

// RequestLogger asigna un request id (o usa el X-Request-Id recibido) y registra
// cada request con método, ruta, estado, duración, usuario y hotel. Nunca registra
// cuerpos ni headers (contraseñas, tokens, fotos).
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" || len(id) > 64 {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		f := &requestFields{RequestID: id}
		w.Header().Set("X-Request-Id", id)
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r.WithContext(context.WithValue(r.Context(), fieldsKey, f)))
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		}
		slog.Log(r.Context(), level, "request",
			"request_id", f.RequestID, "user_id", f.UserID, "hotel_id", f.HotelID,
			"method", r.Method, "path", r.URL.Path, "status", status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

func principal(r *http.Request) domain.Principal {
	p, _ := r.Context().Value(principalKey).(domain.Principal)
	return p
}

// passwordChangeAllowed son las rutas que puede usar alguien que todavía tiene
// que cambiar la contraseña temporal.
var passwordChangeAllowed = map[string]bool{
	"/v1/auth/me":              true,
	"/v1/auth/change-password": true,
}

// Authenticate valida el Bearer token y pone el Principal en el context.
// Sin token o con token inválido responde 401.
func Authenticate(auth ports.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			p, err := auth.Authenticate(r.Context(), token, r.Header.Get("X-Hotel-Id"))
			if err != nil {
				writeError(w, r, err)
				return
			}
			if f := fieldsFrom(r.Context()); f != nil {
				f.UserID, f.HotelID = p.UserID, p.HotelID
			}
			if p.MustChangePassword && !passwordChangeAllowed[r.URL.Path] {
				writeError(w, r, &domain.Error{Kind: domain.KindPasswordChangeRequired, Code: "PASSWORD_CHANGE_REQUIRED",
					Message: "tenés que cambiar la contraseña temporal antes de seguir"})
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
		})
	}
}

func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
