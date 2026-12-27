CREATE TABLE IF NOT EXISTS targets (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    url TEXT NOT NULL UNIQUE,
    interval_seconds INT NOT NULL DEFAULT 30,
    timeout_seconds INT NOT NULL DEFAULT 10,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    current_status VARCHAR(16) NOT NULL DEFAULT 'UNKNOWN',
    consecutive_failures INT NOT NULL DEFAULT 0,
    last_status_code INT NOT NULL DEFAULT 0,
    last_latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
    ssl_expiry_days INT NOT NULL DEFAULT -1,
    last_checked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS check_results (
    id BIGSERIAL PRIMARY KEY,
    target_id BIGINT NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
    status VARCHAR(16) NOT NULL,
    status_code INT NOT NULL DEFAULT 0,
    latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
    ssl_expiry_days INT NOT NULL DEFAULT -1,
    error_message TEXT NOT NULL DEFAULT '',
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_check_results_target_checked_at
    ON check_results (target_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS incidents (
    id BIGSERIAL PRIMARY KEY,
    target_id BIGINT NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
    status VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    summary TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_incidents_started_at
    ON incidents (started_at DESC);

-- Seed default public endpoints for immediate local demonstration
INSERT INTO targets (name, url, interval_seconds, timeout_seconds)
VALUES
    ('GitHub Status API', 'https://www.githubstatus.com/api/v2/status.json', 30, 10),
    ('Cloudflare DNS', 'https://1.1.1.1', 30, 10),
    ('Google Homepage', 'https://www.google.com', 30, 10)
ON CONFLICT (url) DO NOTHING;
