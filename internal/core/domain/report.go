package domain

type ReportSummary struct {
	TotalIncidentsThisMonth  int    `json:"totalIncidentsThisMonth"`
	AvgResolutionTimeMinutes int    `json:"avgResolutionTimeMinutes"`
	MostAffectedSector       string `json:"mostAffectedSector"`
	ResolutionSuccessRate    string `json:"resolutionSuccessRate"`
}

type RecurringIncident struct {
	ID                   string `json:"id"`
	Rank                 int    `json:"rank"`
	Title                string `json:"title"`
	Category             string `json:"category"`
	Count                int    `json:"count"`
	Percentage           int    `json:"percentage"`
	CommonLocation       string `json:"commonLocation"`
	AvgResolutionMinutes int    `json:"avgResolutionMinutes"`
	HighlightColor       string `json:"highlightColor"`
}

type ExportReportRequest struct {
	DateRange   string `json:"dateRange"`
	Location    string `json:"location"`
	FailureType string `json:"failureType"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	Format      string `json:"format"`
}

type SectorDistribution struct {
	Sector     string `json:"sector"`
	Count      int    `json:"count"`
	Percentage int    `json:"percentage"`
}

