package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// ConsumptionHandler: medidores y lecturas diarias de gas y agua.
type ConsumptionHandler struct {
	consumption ports.ConsumptionService
}

func NewConsumptionHandler(consumption ports.ConsumptionService) *ConsumptionHandler {
	return &ConsumptionHandler{consumption: consumption}
}

func (h *ConsumptionHandler) ListMeters(w http.ResponseWriter, r *http.Request) {
	all, ok := includeInactive(w, r)
	if !ok {
		return
	}
	list, err := h.consumption.Meters(r.Context(), principal(r), all)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, list)
}

// List responde {"items": [...]} con las lecturas del rango (?from=&to=).
func (h *ConsumptionHandler) List(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	list, err := h.consumption.List(r.Context(), principal(r), v.Get("from"), v.Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, domain.Page[domain.ConsumptionReading]{Items: list})
}

// Latest responde {"reading": null} si todavía no hay lecturas.
func (h *ConsumptionHandler) Latest(w http.ResponseWriter, r *http.Request) {
	c, err := h.consumption.Latest(r.Context(), principal(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, map[string]*domain.ConsumptionReading{"reading": c})
}

func (h *ConsumptionHandler) Get(w http.ResponseWriter, r *http.Request) {
	c, err := h.consumption.Get(r.Context(), principal(r), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, c)
}

// Create responde 201 la primera vez y 200 en un reintento con el mismo id.
func (h *ConsumptionHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateConsumptionReadingRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	c, created, err := h.consumption.Create(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	respondWithJSON(w, code, c)
}
