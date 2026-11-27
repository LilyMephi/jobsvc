-- Moves data from the legacy "job" table (pre-TZ schema) into "jobs".
-- On a fresh database this migration is a no-op.
DO $$
BEGIN
    IF to_regclass('public.job') IS NOT NULL AND to_regclass('public.jobs') IS NOT NULL THEN
        INSERT INTO jobs (id, model, payload, status, priority, version, attempt_count,
                          error_message, created_at, updated_at, started_at, finished_at)
        SELECT id, model_name, payload, status, priority, version_job::bigint, attempt_count,
               error_message, created_at, updated_at, started_at, finished_at
        FROM job
        ON CONFLICT (id) DO NOTHING;
    END IF;
END $$;

DROP FUNCTION IF EXISTS insert_job(UUID, TEXT, JSONB, job_status, INT);
DROP FUNCTION IF EXISTS update_order_status(UUID, job_status);

DO $$
BEGIN
    IF to_regclass('public.job') IS NOT NULL THEN
        DROP TABLE job;
    END IF;
END $$;
