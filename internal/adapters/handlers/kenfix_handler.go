package handlers

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// KenfixHandler: Ken-Fix, revisión preventiva de habitaciones.
type KenfixHandler struct {
	kenfix ports.KenfixService
}

func NewKenfixHandler(kenfix ports.KenfixService) *KenfixHandler {
	return &KenfixHandler{kenfix: kenfix}
}

// los respaldos del importador pueden ser grandes (miles de revisiones)
const kenfixImportLimit = 16 << 20

func respond[T any](w http.ResponseWriter, r *http.Request, code int, v T, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, code, v)
}

func decodeInto[T any](w http.ResponseWriter, r *http.Request, limit int64) (T, bool) {
	var req T
	if err := decodeJSON(w, r, &req, limit); err != nil {
		writeError(w, r, err)
		return req, false
	}
	return req, true
}

func (h *KenfixHandler) Plan(w http.ResponseWriter, r *http.Request) {
	v, err := h.kenfix.Plan(r.Context(), principal(r))
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixSettingsRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.UpdateSettings(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) AddRooms(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixRoomsRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.AddRooms(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func roomParam(r *http.Request) (int, error) {
	n, err := strconv.Atoi(chi.URLParam(r, "number"))
	if err != nil || !domain.ValidRoomNumber(n) {
		return 0, domain.NotFound("habitación no encontrada")
	}
	return n, nil
}

func (h *KenfixHandler) UpdateRoom(w http.ResponseWriter, r *http.Request) {
	n, err := roomParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	req, ok := decodeInto[domain.KenfixRoomPatch](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.UpdateRoom(r.Context(), principal(r), n, req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) RoomReviews(w http.ResponseWriter, r *http.Request) {
	n, err := roomParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := h.kenfix.RoomReviews(r.Context(), principal(r), n)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) SetFrequencies(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixFrequenciesRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.SetFrequencies(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) SetUsage(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixUsageRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.SetUsage(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) Reviews(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := h.kenfix.Reviews(r.Context(), principal(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"), q)
	respond(w, r, http.StatusOK, v, err)
}

// CreateReview responde 201 la primera vez y 200 en un reintento con el mismo id.
func (h *KenfixHandler) CreateReview(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixReviewRequest](w, r, 0)
	if !ok {
		return
	}
	v, created, err := h.kenfix.CreateReview(r.Context(), principal(r), req)
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	respond(w, r, code, v, err)
}

func (h *KenfixHandler) UpdateReview(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixReviewPatch](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.UpdateReview(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) DeleteReview(w http.ResponseWriter, r *http.Request) {
	if err := h.kenfix.DeleteReview(r.Context(), principal(r), chi.URLParam(r, "id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *KenfixHandler) UploadReviewPhoto(w http.ResponseWriter, r *http.Request) {
	data, err := readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := h.kenfix.AddReviewPhoto(r.Context(), principal(r), chi.URLParam(r, "id"), data)
	respond(w, r, http.StatusCreated, v, err)
}

func (h *KenfixHandler) Blocks(w http.ResponseWriter, r *http.Request) {
	v, err := h.kenfix.Blocks(r.Context(), principal(r), r.URL.Query().Get("status"), r.URL.Query().Get("since"))
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) UpdateBlock(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixBlockPatch](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.UpdateBlock(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) blockOp(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := h.kenfix.BlockOp(r.Context(), principal(r), chi.URLParam(r, "id"), op)
		respond(w, r, http.StatusOK, v, err)
	}
}

func (h *KenfixHandler) ApplyBlockDates(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixBlockDatesRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.ApplyBlockDates(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) MarkBlocksExported(w http.ResponseWriter, r *http.Request) {
	v, err := h.kenfix.MarkBlocksExported(r.Context(), principal(r))
	respond(w, r, http.StatusOK, v, err)
}

// TodayVacancy responde null si todavía no se cargó la lista de hoy.
func (h *KenfixHandler) TodayVacancy(w http.ResponseWriter, r *http.Request) {
	v, err := h.kenfix.TodayVacancy(r.Context(), principal(r))
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) SaveTodayVacancy(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeInto[domain.KenfixVacancyRequest](w, r, 0)
	if !ok {
		return
	}
	v, err := h.kenfix.SaveTodayVacancy(r.Context(), principal(r), req)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) Audit(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := h.kenfix.Audit(r.Context(), principal(r), q)
	respond(w, r, http.StatusOK, v, err)
}

// Import: ?dryRun=true valida y cuenta sin guardar nada.
func (h *KenfixHandler) Import(w http.ResponseWriter, r *http.Request) {
	dry, err := queryBool(r, "dryRun")
	if err != nil {
		writeError(w, r, err)
		return
	}
	req, ok := decodeInto[domain.KenfixImportRequest](w, r, kenfixImportLimit)
	if !ok {
		return
	}
	v, err := h.kenfix.Import(r.Context(), principal(r), req, dry != nil && *dry)
	respond(w, r, http.StatusOK, v, err)
}

func (h *KenfixHandler) NotifyToday(w http.ResponseWriter, r *http.Request) {
	v, err := h.kenfix.NotifyToday(r.Context(), principal(r))
	respond(w, r, http.StatusOK, v, err)
}

// Routes monta /kenfix dentro del grupo autenticado.
func (h *KenfixHandler) Routes(r chi.Router) {
	r.Get("/plan", h.Plan)
	r.Put("/settings", h.UpdateSettings)

	r.Post("/rooms", h.AddRooms)
	r.Put("/rooms/frequencies", h.SetFrequencies)
	r.Put("/rooms/usage", h.SetUsage)
	r.Patch("/rooms/{number}", h.UpdateRoom)
	r.Get("/rooms/{number}/reviews", h.RoomReviews)

	r.Get("/reviews", h.Reviews)
	r.Post("/reviews", h.CreateReview)
	r.Patch("/reviews/{id}", h.UpdateReview)
	r.Delete("/reviews/{id}", h.DeleteReview)
	r.Post("/reviews/{id}/attachments", h.UploadReviewPhoto)

	r.Get("/blocks", h.Blocks)
	r.Post("/blocks/dates", h.ApplyBlockDates)
	r.Post("/blocks/exported", h.MarkBlocksExported)
	r.Patch("/blocks/{id}", h.UpdateBlock)
	r.Post("/blocks/{id}/done", h.blockOp(domain.BlockOpDone))
	r.Post("/blocks/{id}/cancel", h.blockOp(domain.BlockOpCancel))
	r.Post("/blocks/{id}/reopen", h.blockOp(domain.BlockOpReopen))

	r.Get("/vacancy/today", h.TodayVacancy)
	r.Put("/vacancy/today", h.SaveTodayVacancy)

	r.Get("/audit", h.Audit)
	r.Post("/import", h.Import)
	r.Post("/notify-today", h.NotifyToday)
}
