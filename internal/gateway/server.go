package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"example.com/ordergateway/brokerapi"
	"example.com/ordergateway/contract"
	brokerclient "example.com/ordergateway/internal/broker"
	"example.com/ordergateway/internal/orders"
)

type Store interface {
	Get(string) (orders.Record, error)
	ResolveRequest(contract.PlaceOrderRequest) (orders.Record, bool, error)
	Upsert(orders.Record) error
}

type Broker interface {
	PlaceOrder(context.Context, brokerapi.PlaceOrderRequest) (brokerapi.Order, error)
	LookupOrder(context.Context, string) (brokerapi.Order, error)
}

type Server struct {
	store   Store
	broker  Broker
	logger  *slog.Logger
	now     func() time.Time
	newID   func() (string, error)
	placeMu sync.Mutex
}

func NewServer(store Store, broker Broker, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		store:  store,
		broker: broker,
		logger: logger,
		now:    time.Now,
		newID:  newOrderID,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /v1/orders", s.placeOrder)
	mux.HandleFunc("GET /v1/orders/{id}", s.getOrder)

	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) placeOrder(w http.ResponseWriter, r *http.Request) {
	var request contract.PlaceOrderRequest

	if err := decodeJSON(r.Body, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	order, created, err := s.createOrder(r.Context(), request)
	if err != nil {
		s.writePlaceOrderError(w, err)
		return
	}

	status := http.StatusOK

	if created {
		status = http.StatusCreated
	}

	writeJSON(w, status, order)
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	record, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		s.writeGetOrderError(w, err)
		return
	}

	if record.Order.Status == contract.StatusReconcileRequired {
		record = s.tryReconcile(r.Context(), record)
	}

	writeJSON(w, http.StatusOK, record.Order)
}

func (s *Server) createOrder(ctx context.Context, request contract.PlaceOrderRequest) (contract.Order, bool, error) {
	request = orders.NormalizePlaceOrderRequest(request)

	if err := orders.ValidatePlaceOrderRequest(request); err != nil {
		return contract.Order{}, false, err
	}

	s.placeMu.Lock()
	defer s.placeMu.Unlock()

	if existing, found, err := s.store.ResolveRequest(request); err != nil || found {
		if err != nil {
			return contract.Order{}, false, err
		}

		return existing.Order, false, nil
	}

	now := s.now().UTC()

	orderID, err := s.newID()
	if err != nil {
		return contract.Order{}, false, fmt.Errorf("create order id: %w", err)
	}

	record := orders.Record{
		Order: contract.Order{
			ID:              orderID,
			AccountID:       request.AccountID,
			ClientRequestID: request.ClientRequestID,
			Symbol:          request.Symbol,
			Side:            request.Side,
			Quantity:        request.Quantity,
			Status:          contract.StatusPending,
			CreatedAt:       now,
			UpdatedAt:       now,
		},
		Request: request,
		RouteID: orders.RouteIDForOrder(orderID),
	}

	if err := s.store.Upsert(record); err != nil {
		return contract.Order{}, false, fmt.Errorf("save pending order: %w", err)
	}

	brokerOrder, err := s.broker.PlaceOrder(ctx, brokerapi.PlaceOrderRequest{
		RouteID:   record.RouteID,
		AccountID: request.AccountID,
		Symbol:    request.Symbol,
		Side:      request.Side,
		Quantity:  request.Quantity,
	})
	if err != nil {
		record = s.reconcileAfterPlacementError(ctx, record, err)
	} else {
		record = applyBrokerOrder(record, brokerOrder, s.now().UTC())
	}

	if err := s.store.Upsert(record); err != nil {
		return contract.Order{}, false, fmt.Errorf("save broker result: %w", err)
	}

	return record.Order, true, nil
}

func (s *Server) tryReconcile(ctx context.Context, record orders.Record) orders.Record {
	brokerOrder, err := s.broker.LookupOrder(ctx, record.RouteID)
	if err != nil {
		s.logger.Warn("broker lookup did not reconcile order", "order_id", record.Order.ID, "route_id", record.RouteID, "error", err)
		return record
	}

	reconciled := applyBrokerOrder(record, brokerOrder, s.now().UTC())
	if err := s.store.Upsert(reconciled); err != nil {
		s.logger.Error("save reconciled order", "order_id", record.Order.ID, "error", err)
		return record
	}

	return reconciled
}

func (s *Server) reconcileAfterPlacementError(ctx context.Context, record orders.Record, placementErr error) orders.Record {
	if errors.Is(placementErr, brokerclient.ErrTimeout) {
		brokerOrder, lookupErr := s.broker.LookupOrder(ctx, record.RouteID)

		if lookupErr == nil {
			return applyBrokerOrder(record, brokerOrder, s.now().UTC())
		}

		s.logger.Warn("broker placement timed out and lookup did not confirm order", "route_id", record.RouteID, "error", lookupErr)

		return markReconcileRequired(record, "broker placement timed out and lookup could not confirm the result", s.now().UTC())
	}

	if errors.Is(placementErr, brokerclient.ErrUnavailable) {
		s.logger.Warn("broker unavailable while placing order", "route_id", record.RouteID, "error", placementErr)

		return markReconcileRequired(record, "broker was unavailable before the placement result was confirmed", s.now().UTC())
	}

	s.logger.Warn("broker placement failed with unexpected error", "route_id", record.RouteID, "error", placementErr)

	return markReconcileRequired(record, "broker placement result is unknown", s.now().UTC())
}

func applyBrokerOrder(record orders.Record, brokerOrder brokerapi.Order, now time.Time) orders.Record {
	record.Order.ProviderOrderID = brokerOrder.ProviderOrderID
	record.Order.StatusExplanation = brokerOrder.Message
	record.Order.UpdatedAt = now

	switch brokerOrder.Status {
	case brokerapi.StatusWorking:
		record.Order.Status = contract.StatusWorking
	case brokerapi.StatusRejected:
		record.Order.Status = contract.StatusRejected
	default:
		record.Order.Status = contract.StatusReconcileRequired
		record.Order.StatusExplanation = "broker returned an unknown order status"
	}

	return record
}

func markReconcileRequired(record orders.Record, explanation string, now time.Time) orders.Record {
	record.Order.Status = contract.StatusReconcileRequired
	record.Order.StatusExplanation = explanation
	record.Order.UpdatedAt = now

	return record
}

func (s *Server) writePlaceOrderError(w http.ResponseWriter, err error) {
	var validationErr orders.ValidationError

	switch {
	case errors.As(err, &validationErr):
		writeError(w, http.StatusBadRequest, validationErr.Code, validationErr.Message)
	case errors.Is(err, orders.ErrIdempotencyConflict), errors.Is(err, orders.ErrDuplicateLogicalOrder):
		writeError(w, http.StatusConflict, "idempotency_conflict", "client_request_id was already used with different order terms")
	default:
		s.logger.Error("place order failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to place order")
	}
}

func (s *Server) writeGetOrderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, orders.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "order not found")
	default:
		s.logger.Error("get order failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to get order")
	}
}

func decodeJSON(body io.ReadCloser, destination any) error {
	defer body.Close()

	decoder := json.NewDecoder(io.LimitReader(body, 1<<20))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}

	var trailing any

	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("decode JSON: multiple JSON values are not allowed")
		}

		return fmt.Errorf("decode JSON: %w", err)
	}

	return nil
}

func writeError(w http.ResponseWriter, status int, code string, message string) {
	writeJSON(w, status, contract.ErrorResponse{
		Code:    code,
		Message: message,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func newOrderID() (string, error) {
	var bytes [16]byte

	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}

	return "ord_" + hex.EncodeToString(bytes[:]), nil
}
