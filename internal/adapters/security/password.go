// Package security implementa los puertos de contraseñas (bcrypt) y tokens (JWT).
package security

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// BcryptHasher implementa ports.PasswordHasher.
type BcryptHasher struct {
	Cost int
	// hash de referencia para comparar cuando el usuario no existe, así el tiempo
	// de respuesta no revela qué usuarios existen.
	dummy []byte
}

func NewBcryptHasher(cost int) *BcryptHasher {
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	dummy, _ := bcrypt.GenerateFromPassword([]byte("sigema-dummy-password"), cost)
	return &BcryptHasher{Cost: cost, dummy: dummy}
}

func (h *BcryptHasher) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), h.Cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Compare devuelve true si la contraseña coincide con el hash.
// Con hash vacío compara igual contra un hash de referencia y devuelve false.
func (h *BcryptHasher) Compare(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(h.dummy, []byte(password))
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil && !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword)
}
