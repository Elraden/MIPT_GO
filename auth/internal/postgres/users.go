package postgres

import (
	"context"
	"database/sql"
	"errors"

	"cashcraft/auth/internal/service"
)

type Users struct{ DB *sql.DB }

func (u Users) Create(ctx context.Context, email string, hash []byte) (int64, error) {
	var id int64
	err := u.DB.QueryRowContext(ctx, "INSERT INTO users(email,password_hash) VALUES ($1,$2) ON CONFLICT(email) DO NOTHING RETURNING id", email, hash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrExists
	}
	return id, err
}

func (u Users) Find(ctx context.Context, email string) (int64, []byte, error) {
	var id int64
	var hash []byte
	err := u.DB.QueryRowContext(ctx, "SELECT id,password_hash FROM users WHERE email=$1", email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, service.ErrCredentials
	}
	return id, hash, err
}
