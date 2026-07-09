CREATE TABLE IF NOT EXISTS job_events (
    id BIGSERIAL PRIMARY KEY,
    job_id TEXT NOT NULL,
    channel TEXT NOT NULL,
    payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_job_events_job_id_received_at
    ON job_events (job_id, received_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_job_events_channel_received_at
    ON job_events (channel, received_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_job_events_received_at
    ON job_events (received_at DESC, id DESC);
