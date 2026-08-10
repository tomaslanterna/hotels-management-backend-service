package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type ReportHandler struct {
	reportService ports.ReportService
}

func NewReportHandler(reportService ports.ReportService) *ReportHandler {
	return &ReportHandler{
		reportService: reportService,
	}
}

func (h *ReportHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	timeframe := r.URL.Query().Get("timeframe")
	summary, err := h.reportService.GetSummary(r.Context(), timeframe)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, summary)
}

func (h *ReportHandler) GetRecurring(w http.ResponseWriter, r *http.Request) {
	timeframe := r.URL.Query().Get("timeframe")
	recurring, err := h.reportService.GetRecurring(r.Context(), timeframe)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, recurring)
}

func (h *ReportHandler) GetSectors(w http.ResponseWriter, r *http.Request) {
	timeframe := r.URL.Query().Get("timeframe")
	sectors, err := h.reportService.GetSectors(r.Context(), timeframe)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, sectors)
}

func (h *ReportHandler) ExportReport(w http.ResponseWriter, r *http.Request) {
	var req domain.ExportReportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Formato de JSON inválido")
		return
	}

	orders, err := h.reportService.ExportReport(r.Context(), req)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Si solicitan formato CSV, devolver stream CSV plano
	if strings.ToLower(req.Format) == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"reporte_mantenimiento.csv\"")
		w.WriteHeader(http.StatusOK)

		fmt.Fprintln(w, "ID,Fecha,Solicitante,Prioridad,Ubicación,Estado,Tipo de Falla,Descripción,Operador")
		for _, o := range orders {
			opName := ""
			if o.OperatorName != nil {
				opName = *o.OperatorName
			}
			fmt.Fprintf(w, "\"%s\",\"%s\",\"%s\",\"%s\",\"%s\",\"%s\",\"%s\",\"%s\",\"%s\"\n",
				o.ID, o.CreatedAt, o.ApplicantName, o.Priority, o.Location, o.Status, o.FailureType, strings.ReplaceAll(o.Description, "\"", "'"), opName,
			)
		}
		return
	}

	respondWithJSON(w, http.StatusOK, orders)
}
