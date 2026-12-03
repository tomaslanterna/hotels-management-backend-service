package handlers

import (
	"net/http"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type NotificationHandler struct {
	notifications ports.NotificationService
}

func NewNotificationHandler(n ports.NotificationService) *NotificationHandler {
	return &NotificationHandler{notifications: n}
}

func (h *NotificationHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var req domain.SubscribeNotificationRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	resp, err := h.notifications.Subscribe(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, resp)
}
