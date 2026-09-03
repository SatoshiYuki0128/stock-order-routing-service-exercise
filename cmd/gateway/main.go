package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
)

func main() {
	address := os.Getenv("GATEWAY_HTTP_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/orders", notImplemented)
	mux.HandleFunc("GET /v1/orders/{id}", notImplemented)

	logger.Info("starter gateway listening", "address", address)
	if err := http.ListenAndServe(address, mux); err != nil {
		logger.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":    "not_implemented",
		"message": "replace the starter handler with your gateway",
	})
}
