package handlers

import (
	"net/http"

	"hotels-management-backend-service/internal/core/ports"
)

type FilterHandler struct {
	filterService ports.FilterService
}

func NewFilterHandler(filterService ports.FilterService) *FilterHandler {
	return &FilterHandler{
		filterService: filterService,
	}
}

func (h *FilterHandler) GetFilters(w http.ResponseWriter, r *http.Request) {
	filters, err := h.filterService.GetFilters(r.Context())
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, filters)
}
