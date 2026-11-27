DO $$
BEGIN
    CREATE TYPE job_status AS ENUM (
        'pending','queued','running','cancel_requested',
        'succeeded','failed','cancelled'
    );
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS jobs (
  id UUID PRIMARY KEY,
  model TEXT NOT NULL,
  payload JSONB NOT NULL,
  status job_status NOT NULL,
  priority INT NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 10),
  version BIGINT NOT NULL DEFAULT 0,
  attempt_count INTEGER NOT NULL DEFAULT 0,
  error_message TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at    TIMESTAMPTZ,
  finished_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_jobs_active
    ON jobs (priority DESC, created_at)
    WHERE status IN ('pending','queued');
