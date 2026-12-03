package domain

import "errors"

// ErrorKind clasifica los errores de negocio. Los handlers HTTP traducen cada
// tipo a un código (400, 401, 403, 404, 409, 413, 503); cualquier otro error es
// un 500 con un mensaje genérico (el detalle solo va al log).
type ErrorKind string

const (
	KindValidation             ErrorKind = "VALIDATION"
	KindUnauthorized           ErrorKind = "UNAUTHORIZED"
	KindForbidden              ErrorKind = "FORBIDDEN"
	KindPasswordChangeRequired ErrorKind = "PASSWORD_CHANGE_REQUIRED"
	KindNotFound               ErrorKind = "NOT_FOUND"
	KindConflict               ErrorKind = "CONFLICT"
	KindTooLarge               ErrorKind = "TOO_LARGE"
	KindUnavailable            ErrorKind = "UNAVAILABLE"
)

// Error es un error de negocio con un mensaje apto para mostrar al usuario.
type Error struct {
	Kind    ErrorKind
	Code    string // código estable para el front (ej. "TOKEN_EXPIRED"); opcional
	Field   string // campo inválido, en validaciones; opcional
	Message string
}

func (e *Error) Error() string { return e.Message }

func Validation(msg string) error { return &Error{Kind: KindValidation, Message: msg} }

func FieldError(field, msg string) error {
	return &Error{Kind: KindValidation, Field: field, Message: msg}
}

func Unauthorized(code, msg string) error {
	return &Error{Kind: KindUnauthorized, Code: code, Message: msg}
}

func Forbidden(msg string) error { return &Error{Kind: KindForbidden, Message: msg} }

// NotFound se usa también para recursos de otro hotel, así no se revela que existen.
func NotFound(msg string) error { return &Error{Kind: KindNotFound, Message: msg} }

func Conflict(code, msg string) error { return &Error{Kind: KindConflict, Code: code, Message: msg} }

func TooLarge(msg string) error { return &Error{Kind: KindTooLarge, Message: msg} }

func Unavailable(msg string) error { return &Error{Kind: KindUnavailable, Message: msg} }

// AsError devuelve el error de negocio contenido en err, si hay uno.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// IsKind indica si err es un error de negocio del tipo dado.
func IsKind(err error, kind ErrorKind) bool {
	e, ok := AsError(err)
	return ok && e.Kind == kind
}
