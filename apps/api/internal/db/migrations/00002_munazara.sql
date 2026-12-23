-- +goose Up
CREATE TABLE providers (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name                text NOT NULL,
    base_url            text NOT NULL,
    kind                text NOT NULL CHECK (kind IN ('chat', 'decision', 'both')),
    token_enc           bytea,
    token_hint          text NOT NULL DEFAULT '',
    status              text NOT NULL DEFAULT 'unknown',
    status_message      text NOT NULL DEFAULT '',
    models_refreshed_at timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE models (
    provider_id         uuid NOT NULL REFERENCES providers (id) ON DELETE CASCADE,
    model_id            text NOT NULL,
    name                text NOT NULL,
    kind                text NOT NULL CHECK (kind IN ('chat', 'decision')),
    context_length      integer,
    price_in            double precision, -- token başına ABD doları
    price_out           double precision,
    supports_tools      boolean,          -- NULL: sağlayıcı bildirmiyor
    supports_structured boolean,
    manual              boolean NOT NULL DEFAULT false,
    PRIMARY KEY (provider_id, model_id)
);

CREATE TABLE team_templates (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    model       jsonb, -- takımın varsayılan modeli
    leader      jsonb NOT NULL,
    agents      jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Hazır doldurulmuş münazara kurulumları.
CREATE TABLE debate_templates (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    setup       jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_settings (
    user_id  uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    settings jsonb NOT NULL,
    jury     jsonb NOT NULL
);

CREATE TABLE debates (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    topic          text NOT NULL,
    setup          jsonb NOT NULL, -- şablon, prompt ve modellerin başlangıç anındaki kopyası
    status         text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'completed', 'stopped', 'error')),
    step           text NOT NULL DEFAULT 'research',
    current_round  integer NOT NULL DEFAULT 1,
    threshold      double precision NOT NULL,
    stop_requested boolean NOT NULL DEFAULT false, -- "Tur sonunda kes"
    winner         integer,
    end_reason     text,
    verdict        jsonb,
    error          text,
    cost           double precision NOT NULL DEFAULT 0,
    cost_partial   boolean NOT NULL DEFAULT false, -- bazı çağrıların ücreti bilinmiyor
    created_at     timestamptz NOT NULL DEFAULT now(),
    finished_at    timestamptz
);
CREATE INDEX ON debates (user_id, created_at DESC);
CREATE INDEX ON debates (created_at) WHERE status = 'running';

CREATE TABLE debate_teams (
    debate_id       uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    idx             integer NOT NULL,
    name            text NOT NULL,
    side            text NOT NULL,
    percent         double precision, -- son değerlendirmedeki kazanma yüzdesi
    withdrawn_round integer,
    withdraw_reason text NOT NULL DEFAULT '',
    PRIMARY KEY (debate_id, idx)
);

CREATE TABLE rounds (
    debate_id   uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    number      integer NOT NULL,
    percents    jsonb, -- takım sırasına göre; o turda yarışmayan takım için null
    threshold   double precision,
    cost        double precision NOT NULL DEFAULT 0,
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    PRIMARY KEY (debate_id, number)
);

-- Bir agent'ın bir turdaki tek işi.
CREATE TABLE agent_runs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    debate_id   uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    round       integer NOT NULL,
    team_idx    integer NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('plan', 'research', 'presentation')),
    agent_idx   integer NOT NULL, -- lider için 0
    role        text NOT NULL,
    model       text NOT NULL,
    status      text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'running', 'done', 'failed')),
    task        text NOT NULL DEFAULT '',
    activity    text NOT NULL DEFAULT '',
    summary     text NOT NULL DEFAULT '',
    report      text NOT NULL DEFAULT '',
    plan        jsonb,
    searches    jsonb NOT NULL DEFAULT '[]',
    sources     jsonb NOT NULL DEFAULT '[]',
    error       text NOT NULL DEFAULT '',
    started_at  timestamptz,
    finished_at timestamptz,
    UNIQUE (debate_id, round, team_idx, kind, agent_idx)
);

CREATE TABLE source_checks (
    debate_id   uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    round       integer NOT NULL,
    team_idx    integer NOT NULL,
    idx         integer NOT NULL,
    claim       text NOT NULL,
    url         text NOT NULL,
    title       text NOT NULL DEFAULT '',
    result      text NOT NULL CHECK (result IN ('supported', 'rejected', 'unreachable', 'unchecked')),
    probability double precision,
    note        text NOT NULL DEFAULT '',
    PRIMARY KEY (debate_id, round, team_idx, idx)
);

CREATE TABLE evaluations (
    debate_id  uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    round      integer NOT NULL,
    juror_idx  integer NOT NULL,
    status     text NOT NULL CHECK (status IN ('running', 'done', 'failed')),
    scores     jsonb NOT NULL DEFAULT '[]',
    error      text NOT NULL DEFAULT '',
    PRIMARY KEY (debate_id, round, juror_idx)
);

CREATE TABLE comments (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    debate_id  uuid NOT NULL REFERENCES debates (id) ON DELETE CASCADE,
    round      integer NOT NULL, -- yorumun iletileceği tur
    body       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON comments (debate_id, round);

-- +goose Down
DROP TABLE comments, evaluations, source_checks, agent_runs, rounds, debate_teams, debates,
    user_settings, debate_templates, team_templates, models, providers;
