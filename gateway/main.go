package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	authpb "cashcraft/auth/auth/v1"
	"cashcraft/auth/token"
	"gateway/internal/api"
	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	key, err := token.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	authAddr := os.Getenv("AUTH_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50052"
	}
	authConn := connect("Auth", authAddr)
	defer authConn.Close()
	auth := authpb.NewAuthServiceClient(authConn)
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

	conn := connect("Ledger", addr)
	defer conn.Close()
	health := healthpb.NewHealthClient(conn)

	mux := http.NewServeMux()
	protected := http.NewServeMux()
	apiHandler := api.NewHandler(pb.NewLedgerServiceClient(conn))
	mux.HandleFunc("/ping", api.PingHandler(health))
	protected.HandleFunc("/api/transactions", apiHandler.TransactionHandler)
	protected.HandleFunc("/api/transactions/bulk", apiHandler.BulkTransactionsHandler)
	protected.HandleFunc("/api/budgets", apiHandler.BudgetsHandler)
	protected.HandleFunc("/api/reports/summary", apiHandler.ReportSummaryHandler)

	protected.HandleFunc("/api/transactions/import.csv", apiHandler.ImportCSV)
	protected.HandleFunc("/api/transactions/export.csv", apiHandler.ExportCSV)
	mux.HandleFunc("/api/auth/register", api.AuthHandler(auth, true))
	mux.HandleFunc("/api/auth/login", api.AuthHandler(auth, false))
	mux.Handle("/api/", api.RequireToken(key, protected))
	handler := api.TimeoutMiddleware(http.MaxBytesHandler(mux, 3<<20), timeout)
	handler = api.LoggingMiddleware(handler)
	log.Println("Gateway started on port 8080")
	server := http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: timeout + 5*time.Second}
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Gateway stopped: %v", err)
	}
}

func connect(name, addr string) *grpc.ClientConn {
	conn, err := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(32<<20)))
	if err != nil {
		log.Fatalf("failed to create %s client: %v", name, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	check, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil {
		log.Fatalf("failed to connect to %s at %s: %v", name, addr, err)
	}
	if check.Status != healthpb.HealthCheckResponse_SERVING {
		log.Fatalf("%s at %s is %s", name, addr, check.Status)
	}
	log.Printf("Connected to %s at %s", name, addr)
	return conn
}
