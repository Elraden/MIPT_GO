package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestVerify(t *testing.T) {
	t.Setenv("JWT_SECRET", "short")
	if _, err := FromEnv(); err == nil {
		t.Fatal("short key accepted")
	}
	t.Setenv("JWT_SECRET", "test-key-012345678901234567890123456789")
	key, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	valid, err := key.Issue(42, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	expired, _ := key.Issue(42, -time.Minute)
	other, _ := Key("different-test-key").Issue(42, time.Hour)
	zero, _ := key.Issue(0, time.Hour)
	noExpiry, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Issuer: issuer, Subject: "42"}).SignedString([]byte(key))
	for _, tt := range []struct {
		name, header string
		want         int64
	}{
		{"valid", "Bearer " + valid, 42}, {"expired", "Bearer " + expired, 0}, {"wrong key", "Bearer " + other, 0},
		{"missing", "", 0}, {"bad scheme", "Basic " + valid, 0}, {"zero user", "Bearer " + zero, 0}, {"missing expiry", "Bearer " + noExpiry, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := key.Verify(tt.header)
			if got != tt.want || (err == nil) != (tt.want != 0) {
				t.Fatalf("id=%d err=%v", got, err)
			}
		})
	}
}
