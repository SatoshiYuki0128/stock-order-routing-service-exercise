package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	brokerclient "example.com/ordergateway/internal/broker"
	"example.com/ordergateway/internal/gateway"
	"example.com/ordergateway/internal/orders"
)

type config struct {
	HTTPAddr  string
	BrokerURL string
	DataDir   string
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := loadConfig()
	if err != nil {
		logger.Error("invalid gateway configuration", "error", err)
		os.Exit(1)
	}

	store, err := orders.NewFileStore(cfg.DataDir)
	if err != nil {
		logger.Error("open order store", "error", err)
		os.Exit(1)
	}

	broker, err := brokerclient.NewClient(cfg.BrokerURL)
	if err != nil {
		logger.Error("create broker client", "error", err)
		os.Exit(1)
	}

	server := gateway.NewServer(store, broker, logger)

	logger.Info("gateway listening", "address", cfg.HTTPAddr, "broker_url", cfg.BrokerURL, "data_dir", cfg.DataDir)
	if err := http.ListenAndServe(cfg.HTTPAddr, server.Handler()); err != nil {
		logger.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func loadConfig() (config, error) {
	cfg := config{
		HTTPAddr:  strings.TrimSpace(os.Getenv("GATEWAY_HTTP_ADDR")),
		BrokerURL: strings.TrimRight(strings.TrimSpace(os.Getenv("BROKER_URL")), "/"),
		DataDir:   strings.TrimSpace(os.Getenv("GATEWAY_DATA_DIR")),
	}

	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = "127.0.0.1:8080"
	}

	if cfg.BrokerURL == "" {
		return config{}, errors.New("BROKER_URL is required")
	}

	if err := validateHTTPURL(cfg.BrokerURL); err != nil {
		return config{}, fmt.Errorf("BROKER_URL: %w", err)
	}

	if cfg.DataDir == "" {
		return config{}, errors.New("GATEWAY_DATA_DIR is required")
	}

	return cfg, nil
}

func validateHTTPURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("must use http or https")
	}

	if parsed.Host == "" {
		return errors.New("must include a host")
	}

	return nil
}
