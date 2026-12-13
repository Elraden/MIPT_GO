package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"cashcraft/auth/token"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid     = errors.New("valid email and password of 8 to 72 bytes required")
	ErrExists      = errors.New("email already registered")
	ErrCredentials = errors.New("invalid email or password")
)

type Users interface {
	Create(context.Context, string, []byte) (int64, error)
	Find(context.Context, string) (int64, []byte, error)
}

type Service struct {
	Users Users
	Key   token.Key
	TTL   time.Duration
}

func (s *Service) Authenticate(ctx context.Context, email, password string, register bool) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if len(email) > 254 || err != nil || addr.Address != email || len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return "", ErrInvalid
	}
	var id int64
	if register {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return "", err
		}
		id, err = s.Users.Create(ctx, email, hash)
		if err != nil {
			return "", err
		}
	} else {
		var hash []byte
		id, hash, err = s.Users.Find(ctx, email)
		if err != nil {
			return "", err
		}
		if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
			return "", ErrCredentials
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return s.Key.Issue(id, s.TTL)
}
