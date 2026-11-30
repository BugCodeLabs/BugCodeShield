ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS ai_provider TEXT NOT NULL DEFAULT 'ollama',
    ADD COLUMN IF NOT EXISTS ollama_base_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ollama_model TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS agent_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    finding_id UUID NOT NULL REFERENCES findings (id) ON DELETE CASCADE,
    scan_id UUID NOT NULL REFERENCES scans (id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('explain', 'remediate')),
    state TEXT NOT NULL,
    attempt INTEGER NOT NULL DEFAULT 0,
    max_retries INTEGER NOT NULL DEFAULT 3,
    workspace_path TEXT,
    host_workspace TEXT,
    origin_kind TEXT,
    origin_path TEXT,
    origin_revision TEXT,
    error_message TEXT,
    result JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS agent_jobs_finding_idx ON agent_jobs (finding_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_jobs_project_idx ON agent_jobs (project_id, created_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS agent_jobs_active_remediate
    ON agent_jobs (finding_id)
    WHERE kind = 'remediate' AND state NOT IN ('COMPLETED', 'FAILED', 'CANCELLED', 'ROLLED_BACK', 'REJECTED');

CREATE TABLE IF NOT EXISTS agent_job_events (
    id BIGSERIAL PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES agent_jobs (id) ON DELETE CASCADE,
    state TEXT,
    level TEXT NOT NULL DEFAULT 'info',
    message TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS agent_job_events_job_idx ON agent_job_events (job_id, id);

CREATE TABLE IF NOT EXISTS agent_audit_logs (
    id BIGSERIAL PRIMARY KEY,
    job_id UUID REFERENCES agent_jobs (id) ON DELETE SET NULL,
    user_id UUID REFERENCES users (id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
