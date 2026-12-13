package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"cashcraft/auth/token"
	"ledger"
	"ledger/internal/grpcserver"
	pb "ledger/ledger/v1"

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
		<-ctx.Done()
		server.GracefulStop()
	}()

	log.Printf("Ledger gRPC listening on %s", addr)
	if err := server.Serve(listener); err != nil {
		log.Fatalf("Ledger stopped: %v", err)
	}
}
