-- name: ListProviders :many
SELECT p.*, (SELECT count(*) FROM models m WHERE m.provider_id = p.id)::int AS model_count
FROM providers p WHERE p.user_id = $1 ORDER BY p.created_at;

-- name: GetProvider :one
SELECT * FROM providers WHERE id = $1 AND user_id = $2;

-- name: CreateProvider :one
INSERT INTO providers (user_id, name, base_url, kind, token_enc, token_hint)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;

-- name: UpdateProvider :one
UPDATE providers SET name = $3, base_url = $4, kind = $5, token_enc = $6, token_hint = $7
WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: SetProviderStatus :exec
UPDATE providers SET status = $2, status_message = $3 WHERE id = $1;

-- name: MarkModelsRefreshed :exec
UPDATE providers SET models_refreshed_at = now() WHERE id = $1;

-- name: DeleteProvider :execrows
DELETE FROM providers WHERE id = $1 AND user_id = $2;

-- name: ListModels :many
SELECT m.*, p.name AS provider_name FROM models m JOIN providers p ON p.id = m.provider_id
WHERE p.user_id = $1 ORDER BY p.created_at, m.name;

-- name: GetModel :one
SELECT m.*, p.name AS provider_name FROM models m JOIN providers p ON p.id = m.provider_id
WHERE m.provider_id = $1 AND m.model_id = $2 AND p.user_id = $3;

-- name: DeleteFetchedModels :exec
DELETE FROM models WHERE provider_id = $1 AND NOT manual;

-- name: UpsertModel :exec
INSERT INTO models (provider_id, model_id, name, kind, context_length, price_in, price_out, supports_tools, supports_structured, manual)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (provider_id, model_id) DO UPDATE SET
    name = excluded.name, kind = excluded.kind, context_length = excluded.context_length,
    price_in = excluded.price_in, price_out = excluded.price_out, supports_tools = excluded.supports_tools,
    supports_structured = excluded.supports_structured, manual = excluded.manual;

-- name: DeleteManualModel :execrows
DELETE FROM models m USING providers p
WHERE m.provider_id = p.id AND p.user_id = $1 AND m.provider_id = $2 AND m.model_id = $3 AND m.manual;

-- name: ListTeamTemplates :many
SELECT * FROM team_templates WHERE user_id = $1 ORDER BY created_at, name;

-- name: GetTeamTemplate :one
SELECT * FROM team_templates WHERE id = $1 AND user_id = $2;

-- name: CreateTeamTemplate :one
INSERT INTO team_templates (user_id, name, description, model, leader, agents, created_at)
VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp()) RETURNING *;

-- name: UpdateTeamTemplate :one
UPDATE team_templates SET name = $3, description = $4, model = $5, leader = $6, agents = $7, updated_at = now()
WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: DeleteTeamTemplate :execrows
DELETE FROM team_templates WHERE id = $1 AND user_id = $2;

-- name: ListDebateTemplates :many
SELECT * FROM debate_templates WHERE user_id = $1 ORDER BY created_at, name;

-- name: CreateDebateTemplate :one
INSERT INTO debate_templates (user_id, name, description, setup) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: UpdateDebateTemplate :one
UPDATE debate_templates SET name = $3, description = $4, setup = $5, updated_at = now()
WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: DeleteDebateTemplate :execrows
DELETE FROM debate_templates WHERE id = $1 AND user_id = $2;

-- name: GetUserSettings :one
SELECT * FROM user_settings WHERE user_id = $1;

-- name: CreateUserSettings :execrows
INSERT INTO user_settings (user_id, settings, jury) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: SaveSettings :exec
UPDATE user_settings SET settings = $2 WHERE user_id = $1;

-- name: SaveJury :exec
UPDATE user_settings SET jury = $2 WHERE user_id = $1;

-- name: CreateDebate :one
INSERT INTO debates (user_id, topic, setup, threshold) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: CreateDebateTeam :exec
INSERT INTO debate_teams (debate_id, idx, name, side) VALUES ($1, $2, $3, $4);

-- name: ListDebates :many
SELECT id, topic, status, step, current_round, threshold, stop_requested, winner, end_reason, error, cost, cost_partial,
       created_at, finished_at
FROM debates WHERE user_id = $1 ORDER BY created_at DESC;

-- name: ListTeamsOfUser :many
SELECT t.* FROM debate_teams t JOIN debates d ON d.id = t.debate_id
WHERE d.user_id = $1 ORDER BY t.debate_id, t.idx;

-- name: GetDebate :one
SELECT * FROM debates WHERE id = $1 AND user_id = $2;

-- name: DeleteDebate :execrows
DELETE FROM debates WHERE id = $1 AND user_id = $2;

-- name: ListRunningDebates :many
SELECT * FROM debates WHERE status = 'running' ORDER BY created_at;

-- name: GetDebateState :one
SELECT status, stop_requested FROM debates WHERE id = $1;

-- name: SetStep :exec
UPDATE debates SET step = $2 WHERE id = $1 AND status = 'running';

-- name: SetRound :execrows
UPDATE debates SET current_round = $2, step = 'research' WHERE id = $1 AND status = 'running';

-- name: SetThreshold :exec
UPDATE debates SET threshold = $2 WHERE id = $1;

-- name: SetStopRequested :execrows
UPDATE debates SET stop_requested = $3 WHERE id = $1 AND user_id = $2 AND status = 'running' AND step <> 'decision';

-- name: StopDebate :execrows
UPDATE debates SET status = 'stopped', end_reason = 'stopped', finished_at = now()
WHERE id = $1 AND user_id = $2 AND status IN ('running', 'error');

-- name: FailDebate :exec
UPDATE debates SET status = 'error', error = $2 WHERE id = $1 AND status = 'running';

-- name: RetryDebate :execrows
UPDATE debates SET status = 'running', error = NULL WHERE id = $1 AND user_id = $2 AND status = 'error';

-- name: CompleteDebate :execrows
UPDATE debates SET status = 'completed', step = 'decision', winner = $2, end_reason = $3, verdict = $4, finished_at = now()
WHERE id = $1 AND status = 'running';

-- name: AddCost :exec
WITH d AS (UPDATE debates SET cost = debates.cost + sqlc.arg(cost)::float8, cost_partial = debates.cost_partial OR sqlc.arg(partial)::bool WHERE id = sqlc.arg(debate_id))
UPDATE rounds SET cost = rounds.cost + sqlc.arg(cost)::float8 WHERE debate_id = sqlc.arg(debate_id) AND number = sqlc.arg(round);

-- name: DebateStats :one
SELECT count(*) FILTER (WHERE status = 'running')::int AS active,
       coalesce(sum(cost), 0)::float8 AS cost,
       coalesce(bool_or(cost_partial), false)::bool AS cost_partial,
       coalesce(avg(current_round) FILTER (WHERE status = 'completed'), 0)::float8 AS avg_rounds
FROM debates WHERE user_id = $1;

-- name: ModelWins :many
SELECT (d.setup->'teams'->t.idx->'leader'->'model'->>'model_id')::text AS model_id,
       count(*)::int AS played,
       count(*) FILTER (WHERE d.winner = t.idx)::int AS won
FROM debates d JOIN debate_teams t ON t.debate_id = d.id
WHERE d.user_id = $1 AND d.status = 'completed'
GROUP BY 1 ORDER BY won DESC, played;

-- name: ListTeams :many
SELECT * FROM debate_teams WHERE debate_id = $1 ORDER BY idx;

-- name: WithdrawTeam :exec
UPDATE debate_teams SET withdrawn_round = $3, withdraw_reason = $4, percent = NULL WHERE debate_id = $1 AND idx = $2;

-- name: SetTeamPercent :exec
UPDATE debate_teams SET percent = $3 WHERE debate_id = $1 AND idx = $2;

-- name: StartRound :exec
INSERT INTO rounds (debate_id, number) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: FinishRound :exec
UPDATE rounds SET percents = $3, threshold = $4, finished_at = now() WHERE debate_id = $1 AND number = $2;

-- name: ListRounds :many
SELECT * FROM rounds WHERE debate_id = $1 ORDER BY number;

-- name: CreateRun :exec
INSERT INTO agent_runs (debate_id, round, team_idx, kind, agent_idx, role, model, task)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT DO NOTHING;

-- name: GetRun :one
SELECT * FROM agent_runs WHERE debate_id = $1 AND round = $2 AND team_idx = $3 AND kind = $4 AND agent_idx = $5;

-- name: GetRunByID :one
SELECT r.* FROM agent_runs r JOIN debates d ON d.id = r.debate_id WHERE r.id = $1 AND d.user_id = $2;

-- name: StartRun :exec
UPDATE agent_runs SET status = 'running', activity = $2, error = '', searches = '[]', sources = '[]',
    started_at = now(), finished_at = NULL WHERE id = $1;

-- name: SetActivity :exec
UPDATE agent_runs SET activity = $2, searches = $3, sources = $4 WHERE id = $1;

-- name: FinishRun :exec
UPDATE agent_runs SET status = 'done', activity = '', summary = $2, report = $3, plan = $4, finished_at = now() WHERE id = $1;

-- name: FailRun :exec
UPDATE agent_runs SET status = 'failed', activity = '', error = $2, finished_at = now() WHERE id = $1;

-- name: AbortRuns :exec
UPDATE agent_runs SET status = 'failed', activity = '', error = 'Yarıda kesildi', finished_at = now()
WHERE debate_id = $1 AND status IN ('waiting', 'running');

-- name: ListRuns :many
SELECT * FROM agent_runs WHERE debate_id = $1 ORDER BY round, team_idx, kind, agent_idx;

-- name: ListRunSummaries :many
SELECT id, round, team_idx, kind, agent_idx, role, model, status, task, activity, summary, plan, searches,
       jsonb_array_length(sources) AS source_count, (SELECT count(*) FROM tool_calls c WHERE c.run_id = agent_runs.id)::int AS call_count,
       error, started_at, finished_at
FROM agent_runs WHERE agent_runs.debate_id = $1 ORDER BY round, team_idx, kind, agent_idx;

-- name: DeleteChecks :exec
DELETE FROM source_checks WHERE debate_id = $1 AND round = $2 AND team_idx = $3;

-- name: AddCheck :exec
INSERT INTO source_checks (debate_id, round, team_idx, idx, claim, url, title, result, probability, note)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT DO NOTHING;

-- name: ListChecks :many
SELECT * FROM source_checks WHERE debate_id = $1 ORDER BY round, team_idx, idx;

-- name: SetEvaluation :exec
INSERT INTO evaluations (debate_id, round, juror_idx, status, scores, error) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (debate_id, round, juror_idx) DO UPDATE SET status = excluded.status, scores = excluded.scores, error = excluded.error;

-- name: AbortEvaluations :exec
UPDATE evaluations SET status = 'failed', error = 'Yarıda kesildi' WHERE debate_id = $1 AND status = 'running';

-- name: ListEvaluations :many
SELECT * FROM evaluations WHERE debate_id = $1 ORDER BY round, juror_idx;

-- name: ListComments :many
SELECT * FROM comments WHERE debate_id = $1 ORDER BY created_at;

-- name: AddComment :one
INSERT INTO comments (debate_id, round, body)
SELECT d.id, d.current_round + 1, sqlc.arg(body)::text FROM debates d
WHERE d.id = sqlc.arg(debate_id) AND d.user_id = sqlc.arg(user_id) AND d.status = 'running' AND NOT d.stop_requested
  AND d.current_round < (d.setup->'rules'->>'max_rounds')::int
RETURNING *;

-- name: UpdateComment :one
UPDATE comments c SET body = sqlc.arg(body) FROM debates d
WHERE c.id = sqlc.arg(id) AND d.id = c.debate_id AND d.user_id = sqlc.arg(user_id) AND d.status = 'running' AND c.round > d.current_round
RETURNING c.*;

-- name: DeleteComment :execrows
DELETE FROM comments c USING debates d
WHERE c.id = $1 AND d.id = c.debate_id AND d.user_id = $2 AND c.round > d.current_round;

-- name: ListMCPServers :many
SELECT * FROM mcp_servers WHERE user_id = $1 ORDER BY created_at;

-- name: GetMCPServer :one
SELECT * FROM mcp_servers WHERE id = $1 AND user_id = $2;

-- name: LockMCPServer :one
SELECT * FROM mcp_servers WHERE id = $1 FOR UPDATE;

-- name: CreateMCPServer :one
INSERT INTO mcp_servers (user_id, name, url, auth, header, client_id, secret_enc, secret_hint)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: UpdateMCPServer :one
UPDATE mcp_servers SET name = $3, url = $4, auth = $5, header = $6, client_id = $7, secret_enc = $8, secret_hint = $9, grant_enc = $10, tools = $11
WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: SetMCPStatus :one
UPDATE mcp_servers SET status = $2, status_message = $3 WHERE id = $1 RETURNING *;

-- name: SetMCPTools :one
UPDATE mcp_servers SET tools = $2, status = 'ok', status_message = '', refreshed_at = now() WHERE id = $1 RETURNING *;

-- name: EnableMCPTools :one
UPDATE mcp_servers SET tools = (
    SELECT coalesce(jsonb_agg(t || jsonb_build_object('enabled', t ->> 'name' = ANY (sqlc.arg(enabled)::text[])) ORDER BY n), '[]')
    FROM jsonb_array_elements(tools) WITH ORDINALITY AS x (t, n)
) WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: SetMCPGrant :exec
UPDATE mcp_servers SET grant_enc = $2 WHERE id = $1;

-- name: DeleteMCPServer :execrows
DELETE FROM mcp_servers WHERE id = $1 AND user_id = $2;

-- name: AddToolCall :exec
INSERT INTO tool_calls (debate_id, id, run_id, server, tool, arguments, result, failed) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ClearToolCalls :exec
DELETE FROM tool_calls WHERE run_id = $1;

-- name: ListToolCalls :many
-- Sunumda liderin plan öncesi hazırlık çağrıları da gösterilir.
SELECT c.* FROM tool_calls c JOIN agent_runs r ON r.id = c.run_id JOIN agent_runs own ON own.id = $1
WHERE r.id = own.id OR (own.kind = 'presentation' AND r.kind = 'plan' AND r.debate_id = own.debate_id AND r.round = own.round AND r.team_idx = own.team_idx)
ORDER BY c.created_at;

-- name: GetToolCall :one
SELECT c.* FROM tool_calls c JOIN debates d ON d.id = c.debate_id WHERE c.debate_id = $1 AND c.id = $2 AND d.user_id = $3;

-- name: FindToolCall :one
SELECT c.* FROM tool_calls c JOIN agent_runs r ON r.id = c.run_id
WHERE c.debate_id = $1 AND r.team_idx = $2 AND NOT c.failed AND strpos(c.result, sqlc.arg(text)::text) > 0
ORDER BY c.created_at DESC LIMIT 1;

-- name: ListToolSettings :many
SELECT * FROM tool_settings WHERE user_id = $1;

-- name: GetToolSettings :one
SELECT * FROM tool_settings WHERE user_id = $1 AND tool = $2;

-- name: SaveToolSettings :exec
INSERT INTO tool_settings (user_id, tool, options, secret_enc, secret_hint, status, status_message) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id, tool) DO UPDATE SET options = $3, secret_enc = $4, secret_hint = $5, status = $6, status_message = $7;

-- name: SetToolStatus :exec
-- Bu sırada anahtar değiştirildiyse eski anahtarın sonucu yazılmaz.
UPDATE tool_settings SET status = $3, status_message = $4 WHERE user_id = $1 AND tool = $2 AND secret_enc = $5;

-- name: DeleteToolSettings :execrows
DELETE FROM tool_settings WHERE user_id = $1 AND tool = $2;

-- name: ListAccessKeys :many
SELECT * FROM access_keys WHERE user_id = $1 ORDER BY created_at;

-- name: CreateAccessKey :one
INSERT INTO access_keys (user_id, name, hash, hint) VALUES ($1, $2, $3, $4) RETURNING *;

-- name: FindAccessKey :one
SELECT * FROM access_keys WHERE hash = $1;

-- name: TouchAccessKey :exec
UPDATE access_keys SET last_used_at = now() WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: DeleteAccessKey :execrows
DELETE FROM access_keys WHERE id = $1 AND user_id = $2;
