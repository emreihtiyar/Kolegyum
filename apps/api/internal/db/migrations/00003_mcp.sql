-- +goose Up
CREATE TABLE mcp_servers (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text NOT NULL,
    url            text NOT NULL,
    auth           text NOT NULL CHECK (auth IN ('none', 'token', 'oauth')),
    header         text NOT NULL DEFAULT 'Authorization', -- token'ın gönderildiği başlık
    client_id      text NOT NULL DEFAULT '',              -- OAuth: boşsa istemci kendiliğinden kaydedilir
    secret_enc     bytea,                                 -- token veya OAuth istemci parolası
    secret_hint    text NOT NULL DEFAULT '',
    grant_enc      bytea,                                 -- OAuth girişinden gelen izin (JSON)
    status         text NOT NULL DEFAULT 'unknown',
    status_message text NOT NULL DEFAULT '',
    tools          jsonb NOT NULL DEFAULT '[]',
    refreshed_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- Agent'ların MCP araçlarından aldığı sonuçlar. Raporda mcp://<id> ile kaynak gösterilir;
-- denetçi iddiayı buradaki sonuçla karşılaştırır.
CREATE TABLE tool_calls (
    debate_id  uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    id         text NOT NULL,
    run_id     uuid NOT NULL REFERENCES agent_runs (id) ON DELETE CASCADE,
    server     text NOT NULL,
    tool       text NOT NULL,
    arguments  text NOT NULL,
    result     text NOT NULL,
    failed     boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (debate_id, id)
);
CREATE INDEX ON tool_calls (run_id);

-- +goose Down
DROP TABLE tool_calls, mcp_servers;
