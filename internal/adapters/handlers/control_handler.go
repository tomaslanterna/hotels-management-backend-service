package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// ControlHandler: check list diario, rutina de agua caliente, estándares y equipos.
type ControlHandler struct {
	controls ports.ControlService
}

func NewControlHandler(controls ports.ControlService) *ControlHandler {
	return &ControlHandler{controls: controls}
}

func includeInactive(w http.ResponseWriter, r *http.Request) (bool, bool) {
	all, err := queryBool(r, "includeInactive")
	if err != nil {
		writeError(w, r, err)
		return false, false
	}
	return all != nil && *all, true
}

func (h *ControlHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	all, ok := includeInactive(w, r)
	if !ok {
		return
	}
	list, err := h.controls.Templates(r.Context(), principal(r), r.URL.Query().Get("type"), all)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, list)
}

func (h *ControlHandler) ListStandards(w http.ResponseWriter, r *http.Request) {
	list, err := h.controls.Standards(r.Context(), principal(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, list)
}

func (h *ControlHandler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateControlItemRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	item, err := h.controls.UpdateItem(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, item)
}

func (h *ControlHandler) ListRuns(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v := r.URL.Query()
	withValues, err := queryBool(r, "withValues")
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := h.controls.ListRuns(r.Context(), principal(r), v.Get("type"), v.Get("from"), v.Get("to"), withValues != nil && *withValues, q)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, page)
}

// LatestRun responde {"run": null} si todavía no hay ninguno.
func (h *ControlHandler) LatestRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.controls.LatestRun(r.Context(), principal(r), r.URL.Query().Get("type"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, map[string]*domain.ControlRun{"run": run})
}

func (h *ControlHandler) GetRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.controls.GetRun(r.Context(), principal(r), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, run)
}

// CreateRun responde 201 la primera vez y 200 (con el mismo control) en un reintento.
func (h *ControlHandler) CreateRun(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateControlRunRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	run, created, err := h.controls.CreateRun(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	respondWithJSON(w, code, run)
}

func (h *ControlHandler) UploadRunPhoto(w http.ResponseWriter, r *http.Request) {
	data, err := readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	att, err := h.controls.AddRunPhoto(r.Context(), principal(r), chi.URLParam(r, "id"), data)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, att)
}

func (h *ControlHandler) ListEquipment(w http.ResponseWriter, r *http.Request) {
	all, ok := includeInactive(w, r)
	if !ok {
		return
	}
	list, err := h.controls.ListEquipment(r.Context(), principal(r), all)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, list)
}

func (h *ControlHandler) CreateEquipment(w http.ResponseWriter, r *http.Request) {
	var req domain.EquipmentRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	e, err := h.controls.CreateEquipment(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, e)
}

func (h *ControlHandler) UpdateEquipment(w http.ResponseWriter, r *http.Request) {
	var req domain.EquipmentRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	e, err := h.controls.UpdateEquipment(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, e)
}
