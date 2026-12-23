-- +goose Up
CREATE TABLE users (
    id         uuid PRIMARY KEY,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Giriş sistemi gelene kadar kullanılan tek sabit kullanıcı.
INSERT INTO users (id, name) VALUES ('00000000-0000-0000-0000-000000000001', 'Varsayılan kullanıcı');

-- +goose Down
DROP TABLE users;
