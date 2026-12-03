package handlers

import (
	"net/http"

	"hotels-management-backend-service/internal/core/ports"
)

// HomeHandler: pantalla de Inicio.
type HomeHandler struct {
	home ports.HomeService
}

func NewHomeHandler(home ports.HomeService) *HomeHandler { return &HomeHandler{home: home} }

func (h *HomeHandler) Today(w http.ResponseWriter, r *http.Request) {
	out, err := h.home.Today(r.Context(), principal(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, out)
}
