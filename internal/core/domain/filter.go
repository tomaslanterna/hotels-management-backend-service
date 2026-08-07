package domain

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type FiltersResponse struct {
	StatusOptions      []Option `json:"statusOptions"`
	PriorityOptions    []Option `json:"priorityOptions"`
	LocationOptions    []Option `json:"locationOptions"`
	FailureTypeOptions []Option `json:"failureTypeOptions"`
}
