package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "cashcraft/auth/auth/v1"
	"cashcraft/auth/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestRequireToken(t *testing.T) {
	key := token.Key("unit-test-key-for-authorization-middleware")
	valid, err := key.Issue(5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expired, _ := key.Issue(5, -time.Minute)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		md, _ := metadata.FromOutgoingContext(r.Context())
		if md.Get("authorization")[0] != "Bearer "+valid {
			t.Fatal("missing authorization metadata")
		}
		w.WriteHeader(204)
	})
	for _, tt := range []struct {
		header string
		code   int
	}{
		{"", 401}, {"Bearer invalid", 401}, {"Bearer " + expired, 401}, {"Bearer " + valid, 204},
	} {
		r := httptest.NewRequest("GET", "/api/budgets", nil)
		r.Header.Set("Authorization", tt.header)
		w := httptest.NewRecorder()
		RequireToken(key, next).ServeHTTP(w, r)
		if w.Code != tt.code {
			t.Fatalf("expected %d, got %d", tt.code, w.Code)
		}
		if w.Code == 401 {
			assertJSONResponse(t, w, "invalid or expired token")
		}
	}
}

type authStub struct{ pb.AuthServiceClient }

func (authStub) Register(ctx context.Context, req *pb.Credentials, opts ...grpc.CallOption) (*pb.Token, error) {
	if req.Email == "existing@example.org" {
		return nil, status.Error(codes.AlreadyExists, "email already registered")
	}
	return &pb.Token{AccessToken: "signed", ExpiresIn: 3600}, nil
}

func (authStub) Login(ctx context.Context, req *pb.Credentials, opts ...grpc.CallOption) (*pb.Token, error) {
	return nil, status.Error(codes.Unauthenticated, "invalid email or password")
}

func TestAuthHandler(t *testing.T) {
	for _, tt := range []struct {
		register bool
		body     string
		code     int
	}{
		{true, `{"email":"new@example.org","password":"testing!"}`, 201},
		{true, `{"email":"existing@example.org"}`, 409},
		{true, `{} {}`, 400},
		{false, `{}`, 401},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(tt.body))
		AuthHandler(authStub{}, tt.register)(w, r)
		if w.Code != tt.code {
			t.Fatalf("expected %d, got %d: %s", tt.code, w.Code, w.Body.String())
		}
		assertJSONResponse(t, w, "")
		if w.Code == 201 && (!strings.Contains(w.Body.String(), `"access_token":"signed"`) || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("unexpected token response")
		}
	}
}
