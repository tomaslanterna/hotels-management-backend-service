package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// orderBodyLimit admite una foto de 5 MB en base64 dentro del JSON.
const orderBodyLimit = 8 << 20

type OrderHandler struct {
	orders ports.OrderService
}

func NewOrderHandler(orders ports.OrderService) *OrderHandler {
	return &OrderHandler{orders: orders}
}

// GetOrders devuelve un array (como antes). Si hay más resultados, el cursor
// para la página siguiente va en el header X-Next-Cursor (?before=...).
func (h *OrderHandler) GetOrders(w http.ResponseWriter, r *http.Request) {
	q, err := pageQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v := r.URL.Query()
	f := domain.OrderFilter{
		Status:        v.Get("status"),
		Priority:      v.Get("priority"),
		Location:      v.Get("location"),
		SectorID:      v.Get("sectorId"),
		FailureType:   v.Get("failureType"),
		FailureTypeID: v.Get("failureTypeId"),
		AssignedTo:    v.Get("assignedTo"),
	}
	page, err := h.orders.List(r.Context(), principal(r), f, q)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if page.NextCursor != "" {
		w.Header().Set("X-Next-Cursor", page.NextCursor)
	}
	respondWithJSON(w, http.StatusOK, page.Items)
}

func (h *OrderHandler) GetOrderByID(w http.ResponseWriter, r *http.Request) {
	o, err := h.orders.Get(r.Context(), principal(r), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, o)
}

func (h *OrderHandler) GetOrderEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.orders.Events(r.Context(), principal(r), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, events)
}

func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateOrderRequest
	if err := decodeJSON(w, r, &req, orderBodyLimit); err != nil {
		writeError(w, r, err)
		return
	}
	o, err := h.orders.Create(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, domain.CreateOrderResponse{
		Status: "success", ID: o.ID, Number: o.Number, Message: "Orden de servicio creada correctamente", Order: o,
	})
}

func (h *OrderHandler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateOrderStatusRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	o, err := h.orders.UpdateStatus(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, struct {
		domain.GenericResponse
		Order *domain.Order `json:"order"`
	}{domain.GenericResponse{Status: "success", Message: "Estado de orden actualizado correctamente"}, o})
}

func (h *OrderHandler) UpdateOrder(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateOrderRequest
	if err := decodeJSON(w, r, &req, orderBodyLimit); err != nil {
		writeError(w, r, err)
		return
	}
	o, err := h.orders.Update(r.Context(), principal(r), chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, o)
}

func (h *OrderHandler) UploadPhoto(w http.ResponseWriter, r *http.Request) {
	data, err := readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	att, err := h.orders.AddPhoto(r.Context(), principal(r), chi.URLParam(r, "id"), data)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusCreated, att)
}

// readUpload lee el campo "file" de un multipart/form-data (máximo 5 MB).
func readUpload(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxAttachmentBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, domain.TooLarge("la foto no puede superar los 5 MB")
		}
		return nil, domain.FieldError("file", "mandá la foto como multipart/form-data en el campo \"file\"")
	}
	defer r.MultipartForm.RemoveAll()
	f, _, err := r.FormFile("file")
	if err != nil {
		return nil, domain.FieldError("file", "falta el campo \"file\"")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, domain.MaxAttachmentBytes+1))
	if err != nil {
		return nil, domain.FieldError("file", "no se pudo leer la foto")
	}
	if len(data) > domain.MaxAttachmentBytes {
		return nil, domain.TooLarge("la foto no puede superar los 5 MB")
	}
	return data, nil
}
