package service

import (
	"cashcraft/auth/token"
	"context"
	"testing"
	"time"
)

type fakeUsers map[string][]byte

func (u fakeUsers) Create(ctx context.Context, email string, hash []byte) (int64, error) {
	if u[email] != nil {
		return 0, ErrExists
	}
	u[email] = hash
	return 1, nil
}
func (u fakeUsers) Find(ctx context.Context, email string) (int64, []byte, error) {
	if u[email] == nil {
		return 0, nil, ErrCredentials
	}
	return 1, u[email], nil
}
func TestAuthenticate(t *testing.T) {
	users := fakeUsers{}
	s := Service{Users: users, Key: token.Key("unit-test-key-for-registration-and-login"), TTL: time.Hour}
	const password = "test-pass-123"
	for _, tt := range []struct {
		name, email, pass string
		register          bool
		want              error
	}{
		{"bad email", "invalid", password, true, ErrInvalid},
		{"short password", "user@example.org", "123", true, ErrInvalid},
		{"register", " USER@example.org ", password, true, nil},
		{"duplicate", "user@example.org", password, true, ErrExists},
		{"wrong password", "user@example.org", "wrong-password", false, ErrCredentials},
		{"unknown", "unknown@example.org", password, false, ErrCredentials},
		{"login", "user@example.org", password, false, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			value, err := s.Authenticate(t.Context(), tt.email, tt.pass, tt.register)
			if err != tt.want {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil {
				id, err := s.Key.Verify("Bearer " + value)
				if err != nil || id != 1 || string(users["user@example.org"]) == password {
					t.Fatal("invalid credentials storage or token")
				}
			}
		})
	}
}
