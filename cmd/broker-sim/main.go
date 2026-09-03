package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"example.com/ordergateway/simulator"
)

func main() {
	address := flag.String("addr", "127.0.0.1:9091", "listen address")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	server := &http.Server{
		Addr:    *address,
		Handler: simulator.NewBroker(logger).Handler(),
	}
	logger.Info("broker simulator listening", "address", *address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("broker simulator stopped", "error", err)
		os.Exit(1)
	}
}
