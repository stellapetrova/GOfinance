package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofinance/ledger/internal/app"
	pb "github.com/gofinance/ledger/gen/ledger/v1"
	grpcsrv "github.com/gofinance/ledger/internal/grpc"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a, cleanup, err := app.New(ctx)
	if err != nil {
		log.Fatalf("app init: %v", err)
	}
	defer cleanup()

	// gRPC-сервер
	port := env("LEDGER_PORT", "50051")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen grpc: %v", err)
	}
	s := grpc.NewServer()
	pb.RegisterLedgerServiceServer(s, grpcsrv.NewServer(a.Service))

	go func() {
		log.Printf("Ledger gRPC server started on :%s", port)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("serve grpc: %v", err)
		}
	}()

	// HTTP-сервер метрик на :9090 (Prometheus scrape)
	metricsPort := env("METRICS_PORT", "9090")
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	metricsSrv := &http.Server{Addr: ":" + metricsPort, Handler: mux}
	go func() {
		log.Printf("Ledger metrics server started on :%s", metricsPort)
		if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve metrics: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down...")
	s.GracefulStop()
	_ = metricsSrv.Shutdown(ctx)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func init() { fmt.Println("Ledger service started") }