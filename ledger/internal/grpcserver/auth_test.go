package grpcserver

import (
	"context"
	"testing"
	"time"

	"cashcraft/auth/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"ledger/internal/domain"
)

func TestLedgerAuthentication(t *testing.T) {
	key := token.Key("unit-test-key-for-ledger-authorization")
	value, err := key.Issue(17, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	check := Authenticate(key)
	for _, tt := range []struct {
		name, header string
		want         codes.Code
	}{
		{"missing", "", codes.Unauthenticated},
		{"invalid", "Bearer bad", codes.Unauthenticated},
		{"valid", "Bearer " + value, codes.OK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			md := metadata.Pairs("user-id", "99")
			if tt.header != "" {
				md.Set("authorization", tt.header)
			}
			ctx := metadata.NewIncomingContext(t.Context(), md)
			_, err := check(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/ledger.v1.LedgerService/ListBudgets"}, func(ctx context.Context, req any) (any, error) {
				if tt.want != codes.OK || domain.Owner(ctx) != 17 {
					t.Fatal("unexpected access or wrong owner")
				}
				return nil, nil
			})
			if status.Code(err) != tt.want {
				t.Fatal(err)
			}
		})
	}
}
