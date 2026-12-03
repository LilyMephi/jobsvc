ALTER TABLE jobs ADD COLUMN IF NOT EXISTS idempotency_key TEXT;

-- PostgreSQL treats NULLs as distinct in a unique index, so jobs created
-- without an Idempotency-Key are unaffected.
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_idempotency_key
    ON jobs (idempotency_key);
