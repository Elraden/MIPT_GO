-- +goose Up
ALTER TABLE users
    ADD COLUMN budget_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN budget_version;