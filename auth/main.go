package main

import (
	"context"
	"database/sql"
	"log"
	"net"
	"os"
	"time"

	pb "cashcraft/auth/auth/v1"
	"cashcraft/auth/internal/grpcserver"
	"cashcraft/auth/internal/postgres"
	"cashcraft/auth/internal/service"
	"cashcraft/auth/token"
	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	key, err := token.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	ttl := time.Hour
	if value := os.Getenv("JWT_TTL"); value != "" {
		ttl, err = time.ParseDuration(value)
		if err != nil || ttl < time.Second {
			log.Fatal("invalid JWT_TTL")
		}
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid DATABASE_URL")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("AUTH_PORT")
	if port == "" {
		port = "50052"
	}
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatal(err)
	}
	s := grpc.NewServer()
	pb.RegisterAuthServiceServer(s, &grpcserver.Server{Service: &service.Service{
		Users: postgres.Users{DB: db}, Key: key, TTL: ttl,
	}})
	healthpb.RegisterHealthServer(s, health.NewServer())
	log.Printf("Auth gRPC listening on :%s", port)
	if err := s.Serve(l); err != nil {
		log.Fatal(err)
	}
}
