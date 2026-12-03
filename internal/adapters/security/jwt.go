package security

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"hotels-management-backend-service/internal/core/domain"
)

const issuer = "sigema-api"

// JWTService implementa ports.TokenService con HS256.
type JWTService struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewJWTService exige un secreto de al menos 32 bytes.
func NewJWTService(secret string, ttl time.Duration, now func() time.Time) (*JWTService, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET tiene que tener al menos 32 caracteres")
	}
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	if now == nil {
		now = time.Now
	}
	return &JWTService{secret: []byte(secret), ttl: ttl, now: now}, nil
}

type claims struct {
	HotelID            string `json:"hotel_id,omitempty"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"pwd_change,omitempty"`
	jwt.RegisteredClaims
}

func (s *JWTService) Issue(c domain.TokenClaims) (string, time.Time, error) {
	now := s.now()
	exp := now.Add(s.ttl)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		HotelID:            c.HotelID,
		Role:               string(c.Role),
		MustChangePassword: c.MustChangePassword,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   c.UserID,
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	})
	signed, err := tok.SignedString(s.secret)
	return signed, exp, err
}

func (s *JWTService) Parse(token string) (domain.TokenClaims, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c,
		func(t *jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return domain.TokenClaims{}, domain.Unauthorized("TOKEN_EXPIRED", "la sesión venció, volvé a ingresar")
		}
		return domain.TokenClaims{}, domain.Unauthorized("TOKEN_INVALID", "sesión inválida")
	}
	if c.Subject == "" {
		return domain.TokenClaims{}, domain.Unauthorized("TOKEN_INVALID", "sesión inválida")
	}
	return domain.TokenClaims{
		UserID:             c.Subject,
		HotelID:            c.HotelID,
		Role:               domain.Role(c.Role),
		MustChangePassword: c.MustChangePassword,
	}, nil
}
