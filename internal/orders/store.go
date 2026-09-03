package orders

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"example.com/ordergateway/contract"
)

const storeFileName = "orders.json"

var (
	ErrNotFound              = errors.New("order not found")
	ErrIdempotencyConflict   = errors.New("client request id was already used with different order terms")
	ErrDuplicateLogicalOrder = errors.New("client request id is already linked to another order")
)

type Record struct {
	Order   contract.Order             `json:"order"`
	Request contract.PlaceOrderRequest `json:"request"`
	RouteID string                     `json:"route_id"`
}

type FileStore struct {
	mu                sync.Mutex
	path              string
	orders            map[string]Record
	byClientRequestID map[string]string
}

type snapshot struct {
	Orders []Record `json:"orders"`
}

func NewFileStore(dataDir string) (*FileStore, error) {
	if dataDir == "" {
		return nil, errors.New("data directory is required")
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	store := &FileStore{
		path:              filepath.Join(dataDir, storeFileName),
		orders:            make(map[string]Record),
		byClientRequestID: make(map[string]string),
	}

	if err := store.load(); err != nil {
		return nil, err
	}

	return store, nil
}

func (s *FileStore) Get(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.orders[id]
	if !ok {
		return Record{}, ErrNotFound
	}

	return record, nil
}

func (s *FileStore) FindByClientRequestID(clientRequestID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	orderID, ok := s.byClientRequestID[clientRequestID]
	if !ok {
		return Record{}, ErrNotFound
	}

	record, ok := s.orders[orderID]
	if !ok {
		return Record{}, fmt.Errorf("client request index points to missing order %q", orderID)
	}

	return record, nil
}

func (s *FileStore) ResolveRequest(request contract.PlaceOrderRequest) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	orderID, ok := s.byClientRequestID[request.ClientRequestID]
	if !ok {
		return Record{}, false, nil
	}

	record, ok := s.orders[orderID]
	if !ok {
		return Record{}, false, fmt.Errorf("client request index points to missing order %q", orderID)
	}

	if !sameOrderTerms(record.Request, request) {
		return Record{}, true, ErrIdempotencyConflict
	}

	return record, true, nil
}

func (s *FileStore) List() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()

	records := make([]Record, 0, len(s.orders))

	for _, record := range s.orders {
		records = append(records, record)
	}

	return records
}

func (s *FileStore) Upsert(record Record) error {
	if record.Order.ID == "" {
		return errors.New("order id is required")
	}

	if record.Request.ClientRequestID == "" {
		return errors.New("client request id is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.orders[record.Order.ID]; ok && !sameOrderTerms(existing.Request, record.Request) {
		return ErrIdempotencyConflict
	}

	if existingID, ok := s.byClientRequestID[record.Request.ClientRequestID]; ok && existingID != record.Order.ID {
		return ErrDuplicateLogicalOrder
	}

	s.orders[record.Order.ID] = record
	s.byClientRequestID[record.Request.ClientRequestID] = record.Order.ID

	if err := s.saveLocked(); err != nil {
		return err
	}

	return nil
}

func (s *FileStore) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read order store: %w", err)
	}

	if len(data) == 0 {
		return nil
	}

	var snap snapshot

	if err := json.Unmarshal(data, &snap); err != nil {
		return fmt.Errorf("decode order store: %w", err)
	}

	for _, record := range snap.Orders {
		if record.Order.ID == "" {
			return errors.New("decode order store: order id is required")
		}

		if record.Request.ClientRequestID == "" {
			return errors.New("decode order store: client request id is required")
		}

		if existingID, ok := s.byClientRequestID[record.Request.ClientRequestID]; ok && existingID != record.Order.ID {
			return fmt.Errorf("decode order store: duplicate client request id %q", record.Request.ClientRequestID)
		}

		s.orders[record.Order.ID] = record
		s.byClientRequestID[record.Request.ClientRequestID] = record.Order.ID
	}

	return nil
}

func RouteIDForOrder(orderID string) string {
	return "route_" + orderID
}

func sameOrderTerms(a, b contract.PlaceOrderRequest) bool {
	return a.AccountID == b.AccountID &&
		a.ClientRequestID == b.ClientRequestID &&
		a.Symbol == b.Symbol &&
		a.Side == b.Side &&
		a.Quantity == b.Quantity
}

func (s *FileStore) saveLocked() error {
	records := make([]Record, 0, len(s.orders))

	for _, record := range s.orders {
		records = append(records, record)
	}

	data, err := json.MarshalIndent(snapshot{Orders: records}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode order store: %w", err)
	}

	data = append(data, '\n')
	dir := filepath.Dir(s.path)

	tmp, err := os.CreateTemp(dir, "orders-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary order store: %w", err)
	}

	tmpPath := tmp.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary order store: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary order store: %w", err)
	}

	if err := os.Rename(tmpPath, s.path); err != nil {
		if removeErr := os.Remove(s.path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return fmt.Errorf("replace order store: %w", err)
		}

		if renameErr := os.Rename(tmpPath, s.path); renameErr != nil {
			return fmt.Errorf("replace order store: %w", renameErr)
		}
	}

	return nil
}
