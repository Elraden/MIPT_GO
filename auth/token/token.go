package token

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "cashcraft-auth"

type Key []byte

func FromEnv() (Key, error) {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	return Key(secret), nil
}

func (key Key) Issue(id int64, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer: issuer, Subject: strconv.FormatInt(id, 10),
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
}

func (key Key) Verify(header string) (int64, error) {
	fields := strings.Fields(header)
	invalid := errors.New("invalid or expired token")
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return 0, invalid
	}
	var claims jwt.RegisteredClaims
	t, err := jwt.ParseWithClaims(fields[1], &claims, func(*jwt.Token) (any, error) {
		return []byte(key), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || !t.Valid {
		return 0, invalid
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalid
	}
	return id, nil
}
