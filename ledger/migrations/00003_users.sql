-- +goose Up
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    email TEXT UNIQUE NOT NULL,
    password_hash BYTEA NOT NULL,
    report_version BIGINT NOT NULL DEFAULT 0
);

ALTER TABLE budgets
    ADD COLUMN user_id BIGINT REFERENCES users(id),
    DROP CONSTRAINT budgets_category_key,
    ADD UNIQUE (user_id, category);

ALTER TABLE expenses ADD COLUMN user_id BIGINT REFERENCES users(id);
CREATE INDEX idx_expenses_user_category ON expenses(user_id, category);
CREATE INDEX idx_expenses_user_date ON expenses(user_id, date);

-- +goose Down
ALTER TABLE budgets DROP COLUMN user_id, ADD UNIQUE (category);
ALTER TABLE expenses DROP COLUMN user_id;
DROP TABLE users;
