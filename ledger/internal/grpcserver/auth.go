package grpcserver

import (
	"context"

	"cashcraft/auth/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"ledger/internal/domain"
)

func Authenticate(key token.Key) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if info.FullMethod == healthpb.Health_Check_FullMethodName {
			return handler(ctx, req)
		}
		headers := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(headers) != 1 {
			return nil, status.Error(codes.Unauthenticated, "authorization required")
		}
		id, err := key.Verify(headers[0])
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, err.Error())
		}
		return handler(domain.WithOwner(ctx, id), req)
	}
}
