package handlers

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type ReportHandler struct {
	reportService ports.ReportService
}

func NewReportHandler(reportService ports.ReportService) *ReportHandler {
	return &ReportHandler{reportService: reportService}
}

// reportQuery lee el período: ?from=&to= o ?timeframe=.
func reportQuery(r *http.Request) domain.ReportQuery {
	v := r.URL.Query()
	return domain.ReportQuery{Timeframe: v.Get("timeframe"), From: v.Get("from"), To: v.Get("to")}
}

func (h *ReportHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.reportService.GetSummary(r.Context(), principal(r), reportQuery(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, summary)
}

func (h *ReportHandler) GetRecurring(w http.ResponseWriter, r *http.Request) {
	recurring, err := h.reportService.GetRecurring(r.Context(), principal(r), reportQuery(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, recurring)
}

func (h *ReportHandler) GetKPIs(w http.ResponseWriter, r *http.Request) {
	kpis, err := h.reportService.GetKPIs(r.Context(), principal(r), reportQuery(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, kpis)
}

func (h *ReportHandler) GetSectors(w http.ResponseWriter, r *http.Request) {
	sectors, err := h.reportService.GetSectors(r.Context(), principal(r), reportQuery(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	respondWithJSON(w, http.StatusOK, sectors)
}

// csvCell evita que Excel interprete una celda como fórmula (inyección CSV).
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (h *ReportHandler) ExportReport(w http.ResponseWriter, r *http.Request) {
	var req domain.ExportReportRequest
	if err := decodeJSON(w, r, &req, 0); err != nil {
		writeError(w, r, err)
		return
	}
	orders, loc, err := h.reportService.ExportReport(r.Context(), principal(r), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if !strings.EqualFold(req.Format, "csv") {
		respondWithJSON(w, http.StatusOK, orders)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="reporte_mantenimiento.csv"`)
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Número", "Fecha", "Solicitante", "Prioridad", "Sector", "Ubicación", "Estado", "Tipo de Falla", "Descripción", "Operador", "Resuelta"})
	for _, o := range orders {
		op, resolved := "", ""
		if o.OperatorName != nil {
			op = *o.OperatorName
		}
		if o.ResolvedAt != nil {
			resolved = o.ResolvedAt.In(loc).Format("2006-01-02 15:04")
		}
		row := []string{strconv.Itoa(o.Number), o.CreatedAt.In(loc).Format("2006-01-02 15:04"), o.ApplicantName, string(o.Priority),
			o.Sector, o.Location, string(o.Status), o.FailureType, o.Description, op, resolved}
		for i := range row {
			row[i] = csvCell(row[i])
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}
