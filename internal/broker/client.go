package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/ordergateway/brokerapi"
)

const defaultTimeout = 3 * time.Second

var (
	ErrUnavailable      = errors.New("broker unavailable")
	ErrTimeout          = errors.New("broker response timed out")
	ErrNotFound         = errors.New("broker order not found")
	ErrUnexpectedStatus = errors.New("broker returned unexpected status")
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) (*Client, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")

	if baseURL == "" {
		return nil, errors.New("broker base URL is required")
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse broker base URL: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("broker base URL must use http or https")
	}

	if parsed.Host == "" {
		return nil, errors.New("broker base URL must include a host")
	}

	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
	}, nil
}

func (c *Client) PlaceOrder(ctx context.Context, request brokerapi.PlaceOrderRequest) (brokerapi.Order, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return brokerapi.Order{}, fmt.Errorf("encode broker order request: %w", err)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/orders", bytes.NewReader(body))
	if err != nil {
		return brokerapi.Order{}, fmt.Errorf("create broker order request: %w", err)
	}

	httpRequest.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return brokerapi.Order{}, ErrTimeout
		}
		return brokerapi.Order{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusUnprocessableEntity:
		return decodeBrokerOrder(response.Body)
	case http.StatusGatewayTimeout:
		return brokerapi.Order{}, ErrTimeout
	case http.StatusServiceUnavailable:
		return brokerapi.Order{}, ErrUnavailable
	default:
		return brokerapi.Order{}, statusError(response.StatusCode, response.Body)
	}
}

func (c *Client) LookupOrder(ctx context.Context, routeID string) (brokerapi.Order, error) {
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/orders/"+url.PathEscape(routeID), nil)
	if err != nil {
		return brokerapi.Order{}, fmt.Errorf("create broker lookup request: %w", err)
	}

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return brokerapi.Order{}, ErrTimeout
		}
		return brokerapi.Order{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		return decodeBrokerOrder(response.Body)
	case http.StatusNotFound:
		return brokerapi.Order{}, ErrNotFound
	case http.StatusServiceUnavailable:
		return brokerapi.Order{}, ErrUnavailable
	default:
		return brokerapi.Order{}, statusError(response.StatusCode, response.Body)
	}
}

func decodeBrokerOrder(body io.Reader) (brokerapi.Order, error) {
	var order brokerapi.Order

	decoder := json.NewDecoder(io.LimitReader(body, 1<<20))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&order); err != nil {
		return brokerapi.Order{}, fmt.Errorf("decode broker order response: %w", err)
	}

	return order, nil
}

func statusError(statusCode int, body io.Reader) error {
	var brokerErr brokerapi.ErrorResponse
	decoder := json.NewDecoder(io.LimitReader(body, 1<<20))

	if err := decoder.Decode(&brokerErr); err == nil && brokerErr.Code != "" {
		return fmt.Errorf("%w: status %d: %s: %s", ErrUnexpectedStatus, statusCode, brokerErr.Code, brokerErr.Message)
	}

	return fmt.Errorf("%w: status %d", ErrUnexpectedStatus, statusCode)
}
