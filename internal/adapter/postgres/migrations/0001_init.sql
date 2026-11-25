CREATE TYPE job_status AS ENUM (
'pending','queued','running','cancel_requested',
'succeeded','failed','cancelled'
);

CREATE TABLE IF NOT EXISTS job (
  id UUID PRIMARY KEY,
  model_name TEXT NOT NULL, 
  payload JSONB,
  status job_status NOT NULL,
  priority INT NOT NULL DEFAULT 0,
  version_job INT NOT NULL DEFAULT 0,
  atempt_job INTEGER NOT NULL DEFAULT 0,
  error_message TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at    TIMESTAMPTZ,
  finished_at   TIMESTAMPTZ
);


DROP FUNCTION IF EXISTS insert_job(TEXT, JSONB, job_status, INT);

CREATE OR REPLACE FUNCTION insert_job(
    p_id UUID,
    p_model_name TEXT,
    p_payload JSONB,
    p_status job_status,
    p_priority INT DEFAULT 0
)
RETURNS job
LANGUAGE plpgsql
AS $$
    INSERT INTO job (id, model_name, payload, status, priority, created_at, updated_at)
    VALUES (p_id, p_model_name, p_payload, p_status, p_priority, now(), now())
    RETURNING *;
$$;


DROP FUNCTION IF EXISTS update_order_status(UUID, job_status);

CREATE OR REPLACE FUNCTION update_order_status(id UUID, stat job_status)
RETURNS INTEGER AS $$
DECLARE
    affected INTEGER;
BEGIN
    UPDATE job AS j
    SET status = stat,
        updated_at = now(),
        started_at = CASE
                         WHEN stat = 'running' THEN COALESCE(j.started_at, now())
                         ELSE j.started_at
                     END,
        finished_at = CASE
                          WHEN stat IN ('succeeded', 'failed', 'cancelled') THEN now()
                          ELSE j.finished_at
                      END
    WHERE j.id = update_order_status.id
      AND (
             (j.status = 'pending'  AND stat = 'queued')
          OR (j.status = 'queued'   AND stat = 'running')
          OR (j.status = 'running'  AND stat IN ('succeeded', 'failed', 'cancel_requested'))
          OR (j.status IN ('pending', 'queued') AND stat = 'cancelled')
          OR (j.status = 'cancel_requested' AND stat = 'cancelled')
      );

    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$ LANGUAGE plpgsql;