-- +goose Up
-- Kod içinde tanımlı araçların kullanıcı ayarları. Araçların kendisi veritabanında değildir.
CREATE TABLE tool_settings (
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tool           text NOT NULL,
    options        jsonb NOT NULL DEFAULT '{}',
    secret_enc     bytea,
    secret_hint    text NOT NULL DEFAULT '',
    status         text NOT NULL DEFAULT 'unknown',
    status_message text NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, tool)
);

-- +goose Down
DROP TABLE tool_settings;
