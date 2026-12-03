package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// LogbookHandler: libro de novedades.
type LogbookHandler struct {
	logbook ports.LogbookService
}

func NewLogbookHandler(logbook ports.LogbookService) *LogbookHandler {
	return &LogbookHandler{logbook: logbook}
}

func (h *LogbookHandler) List(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	pending, err := queryBool(r, "pending")
	if err != nil {
		writeError(w, r, err)
		return
	}
	v := r.URL.Query()
	page, err := h.logbook.List(r.Context(), principal(r), ports.LogbookQuery{
		Sector: v.Get("sector"), SectorID: v.Get("sectorId"), From: v.Get("from"), To: v.Get("to"), Pending: pending,
	}, q)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, page)
}

func (h *LogbookHandler) Get(w http.ResponseWriter, r *http.Request) {
	e, err := h.logbook.Get(r.Context(), principal(r), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, e)
}

// Create responde 201 la primera vez y 200 en un reintento con el mismo id.
func (h *LogbookHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateLogbookEntryRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	e, created, err := h.logbook.Create(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	respondWithJSON(w, code, e)
}

func (h *LogbookHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	var req domain.ResolveLogbookEntryRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req, 0); err != nil {
			writeError(w, r, err)
			return
		}
	}
	e, err := h.logbook.Resolve(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, e)
}

func (h *LogbookHandler) UploadPhoto(w http.ResponseWriter, r *http.Request) {
	data, err := readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	att, err := h.logbook.AddPhoto(r.Context(), principal(r), chi.URLParam(r, "id"), data)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, att)
}
