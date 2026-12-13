package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	addr := os.Getenv("LEDGER_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}
	timeout := 2 * time.Second
	if value := os.Getenv("REQUEST_TIMEOUT"); value != "" {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			log.Fatalf("invalid REQUEST_TIMEOUT: %q", value)
		}
		timeout = d
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to create Ledger client: %v", err)
	}
	defer conn.Close()

	health := healthpb.NewHealthClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	check, err := health.Check(ctx, &healthpb.HealthCheckRequest{}, grpc.WaitForReady(true))
	cancel()
	if err != nil {
		log.Fatalf("failed to connect to Ledger at %s: %v", addr, err)
	}
	if check.Status != healthpb.HealthCheckResponse_SERVING {
		log.Fatalf("Ledger at %s is %s", addr, check.Status)
	}
	log.Printf("Connected to Ledger at %s", addr)

	mux := http.NewServeMux()
	apiHandler := api.NewHandler(pb.NewLedgerServiceClient(conn))
	mux.HandleFunc("/ping", api.PingHandler(health))
	mux.HandleFunc("/api/transactions", apiHandler.TransactionHandler)
	mux.HandleFunc("/api/transactions/bulk", apiHandler.BulkTransactionsHandler)
	mux.HandleFunc("/api/budgets", apiHandler.BudgetsHandler)
	mux.HandleFunc("/api/reports/summary", apiHandler.ReportSummaryHandler)

	handler := api.TimeoutMiddleware(mux, timeout)
	handler = api.LoggingMiddleware(handler)
	log.Println("Gateway started on port 8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatalf("Gateway stopped: %v", err)
	}
}
