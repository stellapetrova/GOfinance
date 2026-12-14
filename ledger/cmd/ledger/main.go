package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "github.com/gofinance/ledger/gen/ledger/v1"
	"github.com/gofinance/ledger/internal/app"
	grpcsrv "github.com/gofinance/ledger/internal/grpc"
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

	port := env("LEDGER_PORT", "50051")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterLedgerServiceServer(s, grpcsrv.NewServer(a.Service))

	go func() {
		log.Printf("Ledger gRPC server started on :%s", port)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	s.GracefulStop()
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func init() {
	fmt.Println("Ledger service started")
}