package domain

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	// ID del registro del catálogo (sectores y tipos de falla); vacío en estados y prioridades.
	ID string `json:"id,omitempty"`
}

type FiltersResponse struct {
	StatusOptions      []Option `json:"statusOptions"`
	PriorityOptions    []Option `json:"priorityOptions"`
	LocationOptions    []Option `json:"locationOptions"`
	FailureTypeOptions []Option `json:"failureTypeOptions"`
}
