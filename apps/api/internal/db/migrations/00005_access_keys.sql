-- +goose Up
-- Kolegyum'un kendi MCP sunucusuna bağlanan araçların anahtarları. Anahtarın yalnızca özeti saklanır.
CREATE TABLE access_keys (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL,
    hash         bytea NOT NULL UNIQUE,
    hint         text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);

-- +goose Down
DROP TABLE access_keys;
