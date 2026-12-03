package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteErrorClientCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/v1/orders", nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	writeError(rr, req, fmt.Errorf("leyendo órdenes: %w", context.Canceled))
	if rr.Code != StatusClientClosedRequest {
		t.Fatalf("pedido cancelado por el cliente: status %d, se esperaba %d", rr.Code, StatusClientClosedRequest)
	}
}

// Si el pedido sigue vivo, un context.Canceled interno es una falla real: 500.
func TestWriteErrorInternalCancelIs500(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
	rr := httptest.NewRecorder()
	writeError(rr, req, fmt.Errorf("leyendo órdenes: %w", context.Canceled))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, se esperaba 500", rr.Code)
	}
}
