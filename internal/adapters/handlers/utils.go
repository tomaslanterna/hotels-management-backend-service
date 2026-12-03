package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
)

// ErrorResponse es el cuerpo de todos los errores. Code y Field son opcionales.
type ErrorResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Field   string `json:"field,omitempty"`
}

func respondWithJSON(w http.ResponseWriter, code int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":"error","message":"error al codificar la respuesta"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func respondWithError(w http.ResponseWriter, code int, message string) {
	respondWithJSON(w, code, ErrorResponse{Status: "error", Message: message})
}

var kindStatus = map[domain.ErrorKind]int{
	domain.KindValidation:             http.StatusBadRequest,
	domain.KindUnauthorized:           http.StatusUnauthorized,
	domain.KindForbidden:              http.StatusForbidden,
	domain.KindPasswordChangeRequired: http.StatusForbidden,
	domain.KindNotFound:               http.StatusNotFound,
	domain.KindConflict:               http.StatusConflict,
	domain.KindTooLarge:               http.StatusRequestEntityTooLarge,
	domain.KindUnavailable:            http.StatusServiceUnavailable,
}

// writeError traduce un error a HTTP. Los errores que no son de dominio se
// registran en el log y el cliente recibe un 500 genérico (nunca el mensaje de la base).
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if de, ok := domain.AsError(err); ok {
		code := kindStatus[de.Kind]
		if code == 0 {
			code = http.StatusBadRequest
		}
		resp := ErrorResponse{Status: "error", Message: de.Message, Code: de.Code, Field: de.Field}
		if resp.Code == "" {
			resp.Code = string(de.Kind)
		}
		respondWithJSON(w, code, resp)
		return
	}
	logger(r).Error("error interno", "err", err)
	respondWithJSON(w, http.StatusInternalServerError, ErrorResponse{Status: "error", Code: "INTERNAL", Message: "error interno, probá de nuevo más tarde"})
}

const defaultBodyLimit = 1 << 20 // 1 MB

// decodeJSON lee el cuerpo como JSON, con límite de tamaño y sin campos desconocidos
// silenciosos (se ignoran, como antes, para no romper al front).
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	if limit <= 0 {
		limit = defaultBodyLimit
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			return domain.TooLarge("el cuerpo del pedido es demasiado grande")
		case errors.Is(err, io.EOF):
			return domain.Validation("falta el cuerpo del pedido")
		default:
			return domain.Validation("formato de JSON inválido")
		}
	}
	return nil
}

// pageQuery lee ?limit= y ?before= (cursor).
func pageQuery(r *http.Request) (domain.PageQuery, error) {
	q := domain.PageQuery{Cursor: r.URL.Query().Get("before")}
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return q, domain.FieldError("limit", "limit tiene que ser un número mayor que 0")
		}
		q.Limit = n
	}
	return q, nil
}

func queryBool(r *http.Request, name string) (*bool, error) {
	s := strings.TrimSpace(r.URL.Query().Get(name))
	if s == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return nil, domain.FieldError(name, name+" tiene que ser true o false")
	}
	return &b, nil
}

func logger(r *http.Request) *slog.Logger {
	if f := fieldsFrom(r.Context()); f != nil {
		return slog.Default().With("request_id", f.RequestID, "user_id", f.UserID, "hotel_id", f.HotelID)
	}
	return slog.Default()
}
