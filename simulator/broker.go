package simulator

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"example.com/ordergateway/brokerapi"
)

type Broker struct {
	mu                 sync.Mutex
	mode               string
	orders             map[string]brokerapi.Order
	submitCalls        int
	lookupCalls        int
	submissionsByRoute map[string]int
	logger             *slog.Logger
}

func NewBroker(logger *slog.Logger) *Broker {
	return &Broker{
		mode:               brokerapi.ModeNormal,
		orders:             make(map[string]brokerapi.Order),
		submissionsByRoute: make(map[string]int),
		logger:             logger,
	}
}

func (b *Broker) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/orders", b.place)
	mux.HandleFunc("GET /v1/orders/{routeID}", b.lookup)
	mux.HandleFunc("POST /__control", b.control)
	mux.HandleFunc("GET /__stats", b.stats)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func (b *Broker) place(w http.ResponseWriter, r *http.Request) {
	var request brokerapi.PlaceOrderRequest
	if err := decodeJSON(r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, brokerapi.ErrorResponse{Code: "invalid_json", Message: err.Error()})
		return
	}
	if strings.TrimSpace(request.RouteID) == "" {
		writeJSON(w, http.StatusBadRequest, brokerapi.ErrorResponse{Code: "missing_route_id", Message: "route_id is required"})
		return
	}

	b.mu.Lock()
	b.submitCalls++
	b.submissionsByRoute[request.RouteID]++
	mode := b.mode
	if existing, ok := b.orders[request.RouteID]; ok {
		b.mu.Unlock()
		writeJSON(w, http.StatusOK, existing)
		return
	}
	if mode == brokerapi.ModeUnavailable {
		b.mu.Unlock()
		writeJSON(w, http.StatusServiceUnavailable, brokerapi.ErrorResponse{Code: "broker_unavailable", Message: "broker is unavailable"})
		return
	}

	status := brokerapi.StatusWorking
	message := "order accepted"
	responseStatus := http.StatusCreated
	if mode == brokerapi.ModeReject {
		status = brokerapi.StatusRejected
		message = "order rejected by broker risk controls"
		responseStatus = http.StatusUnprocessableEntity
	}
	order := brokerapi.Order{
		ProviderOrderID: fmt.Sprintf("broker-%06d", len(b.orders)+1),
		RouteID:         request.RouteID,
		Status:          status,
		Message:         message,
	}
	b.orders[request.RouteID] = order
	b.mu.Unlock()

	b.logger.Info("broker placement handled", "route_id", request.RouteID, "mode", mode, "status", status)
	if mode == brokerapi.ModeAcceptThenTimeout {
		writeJSON(w, http.StatusGatewayTimeout, brokerapi.ErrorResponse{
			Code:    "placement_response_unavailable",
			Message: "the broker accepted the order but its placement response was unavailable",
		})
		return
	}
	writeJSON(w, responseStatus, order)
}

func (b *Broker) lookup(w http.ResponseWriter, r *http.Request) {
	routeID := r.PathValue("routeID")
	b.mu.Lock()
	b.lookupCalls++
	order, ok := b.orders[routeID]
	b.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, brokerapi.ErrorResponse{Code: "not_found", Message: "broker order not found"})
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (b *Broker) control(w http.ResponseWriter, r *http.Request) {
	var request brokerapi.ControlRequest
	if err := decodeJSON(r, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, brokerapi.ErrorResponse{Code: "invalid_json", Message: err.Error()})
		return
	}
	switch request.Mode {
	case brokerapi.ModeNormal, brokerapi.ModeReject, brokerapi.ModeAcceptThenTimeout, brokerapi.ModeUnavailable:
	default:
		writeJSON(w, http.StatusBadRequest, brokerapi.ErrorResponse{Code: "invalid_mode", Message: "unknown simulator mode"})
		return
	}
	b.mu.Lock()
	b.mode = request.Mode
	b.mu.Unlock()
	writeJSON(w, http.StatusOK, request)
}

func (b *Broker) stats(w http.ResponseWriter, _ *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	byRoute := make(map[string]int, len(b.submissionsByRoute))
	for route, count := range b.submissionsByRoute {
		byRoute[route] = count
	}
	writeJSON(w, http.StatusOK, brokerapi.Stats{
		Mode:               b.mode,
		SubmitCalls:        b.submitCalls,
		LookupCalls:        b.lookupCalls,
		UniqueOrders:       len(b.orders),
		SubmissionsByRoute: byRoute,
	})
}

func decodeJSON(r *http.Request, destination any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
