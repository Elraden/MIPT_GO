package grpcserver

import (
	"context"
	"errors"
	"log"
	"time"

	pb "cashcraft/auth/auth/v1"
	"cashcraft/auth/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedAuthServiceServer
	Service *service.Service
}

func (s *Server) Register(ctx context.Context, req *pb.Credentials) (*pb.Token, error) {
	return s.authenticate(ctx, req, true)
}

func (s *Server) Login(ctx context.Context, req *pb.Credentials) (*pb.Token, error) {
	return s.authenticate(ctx, req, false)
}

func (s *Server) authenticate(ctx context.Context, req *pb.Credentials, register bool) (*pb.Token, error) {
	value, err := s.Service.Authenticate(ctx, req.Email, req.Password, register)
	switch {
	case err == nil:
		return &pb.Token{AccessToken: value, ExpiresIn: int64(s.Service.TTL / time.Second)}, nil
	case errors.Is(err, service.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, service.ErrExists):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, service.ErrCredentials):
		return nil, status.Error(codes.Unauthenticated, err.Error())
	case ctx.Err() != nil:
		return nil, status.FromContextError(ctx.Err()).Err()
	default:
		log.Printf("auth error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}
}
