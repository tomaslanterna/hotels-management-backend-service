package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type CatalogHandler struct {
	catalogs ports.CatalogService
}

func NewCatalogHandler(catalogs ports.CatalogService) *CatalogHandler {
	return &CatalogHandler{catalogs: catalogs}
}

func (h *CatalogHandler) GetFilters(w http.ResponseWriter, r *http.Request) {
	f, err := h.catalogs.Filters(r.Context(), principal(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, f)
}

func (h *CatalogHandler) list(kind domain.CatalogKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		all, err := queryBool(r, "includeInactive")
		if err != nil {
			writeError(w, r, err)
			return
		}
		items, err := h.catalogs.List(r.Context(), principal(r), kind, all != nil && *all)
		if err != nil {
			writeError(w, r, err)
			return
		}
		respondWithJSON(w, http.StatusOK, items)
	}
}

func (h *CatalogHandler) create(kind domain.CatalogKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.CatalogItemRequest
		if err := decodeJSON(w, r, &req, 0); err != nil {
			writeError(w, r, err)
			return
		}
		item, err := h.catalogs.Create(r.Context(), principal(r), kind, req)
		if err != nil {
			writeError(w, r, err)
			return
		}
		respondWithJSON(w, http.StatusCreated, item)
	}
}

func (h *CatalogHandler) update(kind domain.CatalogKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.CatalogItemRequest
		if err := decodeJSON(w, r, &req, 0); err != nil {
			writeError(w, r, err)
			return
		}
		item, err := h.catalogs.Update(r.Context(), principal(r), kind, chi.URLParam(r, "id"), req)
		if err != nil {
			writeError(w, r, err)
			return
		}
		respondWithJSON(w, http.StatusOK, item)
	}
}

func (h *CatalogHandler) ListSectors() http.HandlerFunc  { return h.list(domain.CatalogSector) }
func (h *CatalogHandler) CreateSector() http.HandlerFunc { return h.create(domain.CatalogSector) }
func (h *CatalogHandler) UpdateSector() http.HandlerFunc { return h.update(domain.CatalogSector) }
func (h *CatalogHandler) ListFailureTypes() http.HandlerFunc {
	return h.list(domain.CatalogFailureType)
}
func (h *CatalogHandler) CreateFailureType() http.HandlerFunc {
	return h.create(domain.CatalogFailureType)
}
func (h *CatalogHandler) UpdateFailureType() http.HandlerFunc {
	return h.update(domain.CatalogFailureType)
}
