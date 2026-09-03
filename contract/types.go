package contract

import "time"

const (
	StatusPending           = "pending"
	StatusWorking           = "working"
	StatusRejected          = "rejected"
	StatusReconcileRequired = "reconcile_required"
)

type PlaceOrderRequest struct {
	AccountID       string `json:"account_id"`
	ClientRequestID string `json:"client_request_id"`
	Symbol          string `json:"symbol"`
	Side            string `json:"side"`
	Quantity        string `json:"quantity"`
}

type Order struct {
	ID                string    `json:"id"`
	AccountID         string    `json:"account_id"`
	ClientRequestID   string    `json:"client_request_id"`
	Symbol            string    `json:"symbol"`
	Side              string    `json:"side"`
	Quantity          string    `json:"quantity"`
	Status            string    `json:"status"`
	ProviderOrderID   string    `json:"provider_order_id,omitempty"`
	StatusExplanation string    `json:"status_explanation,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
