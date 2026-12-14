package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofinance/gateway/internal/api"
	"github.com/gofinance/gateway/internal/auth"
	"github.com/gofinance/gateway/internal/grpcclient"
)

func main() {
	port := env("GATEWAY_PORT", "8080")
	ledgerAddr := env("LEDGER_ADDR", "ledger:50051")
	ledgerMetricsAddr := env("LEDGER_METRICS_ADDR", "127.0.0.1:9090")
	jwtSecret := env("JWT_SECRET", "secret")

	client, err := grpcclient.New(ledgerAddr)
	if err != nil {
		log.Fatalf("gRPC client: %v", err)
	}
	defer client.Close()

	jwtAuth := auth.New(jwtSecret, 24*time.Hour)

	router := api.NewRouter(client, jwtAuth, ledgerMetricsAddr)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	go func() {
		log.Printf("Gateway started on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func init() {
	fmt.Println("Gateway service started")
}