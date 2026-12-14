package main

import (
	"cashcraft/auth/token"
	"context"
	"errors"
	"ledger"
	"ledger/internal/grpcserver"
	"ledger/internal/metrics"
	pb "ledger/ledger/v1"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	key, err := token.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	svc, cleanup, err := ledger.NewService(ctx)
	if err != nil {
		log.Fatalf("failed to initialize Ledger: %v", err)
	}
	defer cleanup()

	registry := prometheus.NewRegistry()
	metrics.Register(registry)

	metricsPort := os.Getenv("METRICS_PORT")
	if metricsPort == "" {
		metricsPort = "9091"
	}

	metricsAddr := net.JoinHostPort("0.0.0.0", metricsPort)

	metricsServer := metrics.NewServer(metricsAddr, registry)

	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	addr := net.JoinHostPort("0.0.0.0", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", addr, err)
	}

	server := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.Authenticate(key)))
	pb.RegisterLedgerServiceServer(server, grpcserver.New(svc))
	healthpb.RegisterHealthServer(server, health.NewServer())

	go func() {
		log.Printf("metrics server starting on %s", metricsAddr)

		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("metrics server error: %v", err)
		}
	}()

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("metrics shutdown error: %v", err)
		}
		server.GracefulStop()
	}()

	log.Printf("Ledger gRPC listening on %s", addr)
	if err := server.Serve(listener); err != nil {
		log.Fatalf("Ledger stopped: %v", err)
	}
}
