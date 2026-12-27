export interface Target {
  id: number;
  name: string;
  url: string;
  interval_seconds: number;
  timeout_seconds: number;
  enabled: boolean;
  current_status: 'UP' | 'DOWN' | 'DEGRADED' | 'UNKNOWN';
  consecutive_failures: number;
  last_status_code: number;
  last_latency_ms: number;
  ssl_expiry_days: number;
  uptime_24h: number;
  uptime_7d: number;
  last_checked_at?: string;
  created_at: string;
}

export interface Incident {
  id: number;
  target_id: number;
  target_name: string;
  target_url: string;
  status: 'OPEN' | 'RESOLVED';
  summary: string;
  started_at: string;
  resolved_at?: string;
}

export interface StatusOverview {
  overall_status: 'OPERATIONAL' | 'DEGRADED' | 'MAJOR_OUTAGE';
  total_targets: number;
  up_targets: number;
  down_targets: number;
  avg_latency_ms: number;
  uptime_24h: number;
  uptime_7d: number;
  targets: Target[];
  recent_incidents: Incident[];
  generated_at: string;
}

export interface LatencyPoint {
  checked_at: string;
  latency_ms: number;
  status: string;
}

export interface TargetChecksResponse {
  target_id: number;
  checks: LatencyPoint[];
  count: number;
}

export interface CreateTargetPayload {
  name: string;
  url: string;
  interval_seconds: number;
  timeout_seconds: number;
}
