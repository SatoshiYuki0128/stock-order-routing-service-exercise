package brokerapi

const (
	StatusWorking  = "working"
	StatusRejected = "rejected"

	ModeNormal            = "normal"
	ModeReject            = "reject"
	ModeAcceptThenTimeout = "accept_then_timeout"
	ModeUnavailable       = "unavailable"
)

type PlaceOrderRequest struct {
	RouteID   string `json:"route_id"`
	AccountID string `json:"account_id"`
	Symbol    string `json:"symbol"`
	Side      string `json:"side"`
	Quantity  string `json:"quantity"`
}

type Order struct {
	ProviderOrderID string `json:"provider_order_id"`
	RouteID         string `json:"route_id"`
	Status          string `json:"status"`
	Message         string `json:"message,omitempty"`
}

type ControlRequest struct {
	Mode string `json:"mode"`
}

type Stats struct {
	Mode               string         `json:"mode"`
	SubmitCalls        int            `json:"submit_calls"`
	LookupCalls        int            `json:"lookup_calls"`
	UniqueOrders       int            `json:"unique_orders"`
	SubmissionsByRoute map[string]int `json:"submissions_by_route"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
