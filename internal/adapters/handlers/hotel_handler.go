package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type HotelHandler struct {
	hotels ports.HotelService
}

func NewHotelHandler(hotels ports.HotelService) *HotelHandler {
	return &HotelHandler{hotels: hotels}
}

func (h *HotelHandler) List(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := h.hotels.List(r.Context(), principal(r), q)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, page)
}

func (h *HotelHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateHotelRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	hotel, err := h.hotels.Create(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, hotel)
}

func (h *HotelHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateHotelRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	hotel, err := h.hotels.Update(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, hotel)
}
