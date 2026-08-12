package domain

type Order struct {
	ID            string  `json:"id"`
	CreatedAt     string  `json:"createdAt"`
	ApplicantName string  `json:"applicantName"`
	Priority      string  `json:"priority"`
	Location      string  `json:"location"`
	Status        string  `json:"status"`
	Description   string  `json:"description"`
	Observations  string  `json:"observations"`
	FailureType   string  `json:"failureType"`
	PhotoBase64   *string `json:"photoBase64"`
	OperatorName  *string `json:"operatorName"`
}

type OrderFilterParams struct {
	Status      string
	Priority    string
	Location    string
	FailureType string
}

type CreateOrderRequest struct {
	ApplicantName string  `json:"applicantName"`
	Priority      string  `json:"priority"`
	Location      string  `json:"location"`
	FailureType   string  `json:"failureType"`
	Description   string  `json:"description"`
	Observations  string  `json:"observations"`
	PhotoBase64   *string `json:"photoBase64"`
	OperatorName  *string `json:"operatorName"`
	Status        string  `json:"status,omitempty"`
}

type CreateOrderResponse struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Message string `json:"message"`
}

type UpdateOrderStatusRequest struct {
	Status       string `json:"status"`
	OperatorName string `json:"operatorName"`
}

type UpdateOrderRequest struct {
	ApplicantName string  `json:"applicantName,omitempty"`
	Priority      string  `json:"priority,omitempty"`
	Location      string  `json:"location,omitempty"`
	FailureType   string  `json:"failureType,omitempty"`
	Description   string  `json:"description,omitempty"`
	Observations  string  `json:"observations,omitempty"`
	Status        string  `json:"status,omitempty"`
	OperatorName  *string `json:"operatorName,omitempty"`
}
