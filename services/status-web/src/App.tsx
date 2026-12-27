import React, { useCallback, useEffect, useState } from 'react';
import { createTarget, deleteTarget, fetchStatusOverview, fetchTargetChecks } from './api';
import { LatencyPoint, StatusOverview } from './types';

const REFRESH_INTERVAL_MS = 15000;

function LatencySparkline({ points }: { points: LatencyPoint[] }): React.ReactElement {
  if (points.length === 0) {
    return <span className="muted">Pending...</span>;
  }
  const width = 120;
  const height = 28;
  const maxLatency = Math.max(...points.map((p) => p.latency_ms), 1);
  const stepX = points.length > 1 ? width / (points.length - 1) : width;
  const coords = points
    .map((p, idx) => {
      const x = Math.round(idx * stepX);
      const y = Math.round(height - (p.latency_ms / maxLatency) * (height - 6) - 3);
      return `${x},${y}`;
    })
    .join(' ');

  return (
    <svg className="sparkline" width={width} height={height} viewBox={`0 0 ${width} ${height}`}>
      <polyline fill="none" stroke="#3b82f6" strokeWidth="2" points={coords} />
    </svg>
  );
}

function formatStatusLabel(status: StatusOverview['overall_status']): string {
  switch (status) {
    case 'OPERATIONAL':
      return 'All Systems Operational';
    case 'DEGRADED':
      return 'Partial System Degradation';
    case 'MAJOR_OUTAGE':
      return 'Major Service Outage';
  }
}

export function App(): React.ReactElement {
  const [overview, setOverview] = useState<StatusOverview | null>(null);
  const [checksByTarget, setChecksByTarget] = useState<Record<number, LatencyPoint[]>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [intervalSeconds, setIntervalSeconds] = useState(30);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const loadStatus = useCallback(async () => {
    try {
      const data = await fetchStatusOverview();
      setOverview(data);
      setError(null);
      if (data.targets.length > 0) {
        const entries = await Promise.all(
          data.targets.map(async (t) => {
            try {
              const hist = await fetchTargetChecks(t.id, 20);
              return [t.id, hist.checks] as const;
            } catch {
              return [t.id, [] as LatencyPoint[]] as const;
            }
          }),
        );
        setChecksByTarget(Object.fromEntries(entries));
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to reach monitor-api');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadStatus();
    const timer = window.setInterval(() => {
      void loadStatus();
    }, REFRESH_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [loadStatus]);

  async function handleAddTarget(e: React.FormEvent) {
    e.preventDefault();
    setFormError(null);
    setSubmitting(true);
    try {
      await createTarget({
        name,
        url,
        interval_seconds: intervalSeconds,
        timeout_seconds: 10,
      });
      setName('');
      setUrl('');
      await loadStatus();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Failed to create target');
    } finally {
      setSubmitting(false);
    }
  }

  async function handleRemoveTarget(id: number) {
    try {
      await deleteTarget(id);
      await loadStatus();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to remove target');
    }
  }

  return (
    <div className="page">
      <header className="header">
        <div>
          <p className="eyebrow">PULSEGUARD CLOUD-NATIVE SRE</p>
          <h1>Service Uptime &amp; Status Page</h1>
        </div>
        <button className="btn-secondary" onClick={() => void loadStatus()} type="button">
          Refresh Now
        </button>
      </header>

      {error && <div className="banner banner-error">API Notice: {error}</div>}

      {loading && !overview ? (
        <div className="card">Loading telemetry from monitor-api...</div>
      ) : (
        overview && (
          <>
            <section className={`banner banner-${overview.overall_status.toLowerCase()}`}>
              <span className="dot" />
              <div>
                <strong>{formatStatusLabel(overview.overall_status)}</strong>
                <span className="muted">
                  {' '}
                  — Updated {new Date(overview.generated_at).toLocaleTimeString()}
                </span>
              </div>
            </section>

            <section className="kpi-grid">
              <div className="kpi-card">
                <span className="kpi-label">24h Uptime</span>
                <strong className="kpi-value">{overview.uptime_24h.toFixed(2)}%</strong>
              </div>
              <div className="kpi-card">
                <span className="kpi-label">7d Uptime</span>
                <strong className="kpi-value">{overview.uptime_7d.toFixed(2)}%</strong>
              </div>
              <div className="kpi-card">
                <span className="kpi-label">Avg Latency</span>
                <strong className="kpi-value">{overview.avg_latency_ms.toFixed(1)} ms</strong>
              </div>
              <div className="kpi-card">
                <span className="kpi-label">Healthy Targets</span>
                <strong className="kpi-value">
                  {overview.up_targets} / {overview.total_targets}
                </strong>
              </div>
            </section>

            <section className="card">
              <div className="card-header">
                <h2>Monitored Endpoints</h2>
                <span className="muted">Auto-refreshes every 15s</span>
              </div>

              {overview.targets.length === 0 ? (
                <p className="muted">No targets configured yet. Add an endpoint below to begin probing.</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Service</th>
                        <th>Status</th>
                        <th>24h Uptime</th>
                        <th>Latency</th>
                        <th>Trend</th>
                        <th>TLS Cert</th>
                        <th>HTTP</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {overview.targets.map((target) => (
                        <tr key={target.id}>
                          <td>
                            <div className="service-name">{target.name}</div>
                            <div className="service-url">{target.url}</div>
                          </td>
                          <td>
                            <span className={`pill pill-${target.current_status.toLowerCase()}`}>
                              {target.current_status}
                            </span>
                          </td>
                          <td>{target.uptime_24h.toFixed(2)}%</td>
                          <td>{target.last_latency_ms.toFixed(1)} ms</td>
                          <td>
                            <LatencySparkline points={checksByTarget[target.id] ?? []} />
                          </td>
                          <td>
                            {target.ssl_expiry_days >= 0 ? (
                              <span
                                className={
                                  target.ssl_expiry_days <= 14 ? 'ssl-warn' : 'ssl-ok'
                                }
                              >
                                {target.ssl_expiry_days}d left
                              </span>
                            ) : (
                              <span className="muted">N/A</span>
                            )}
                          </td>
                          <td>{target.last_status_code || '-'}</td>
                          <td>
                            <button
                              className="btn-danger"
                              type="button"
                              onClick={() => void handleRemoveTarget(target.id)}
                            >
                              Remove
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>

            <section className="two-col">
              <div className="card">
                <h2>Register New Target</h2>
                <form className="target-form" onSubmit={(e) => void handleAddTarget(e)}>
                  <label>
                    Display Name
                    <input
                      type="text"
                      required
                      placeholder="e.g. GitHub API"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                    />
                  </label>
                  <label>
                    Endpoint URL (http/https)
                    <input
                      type="url"
                      required
                      placeholder="https://api.github.com"
                      value={url}
                      onChange={(e) => setUrl(e.target.value)}
                    />
                  </label>
                  <label>
                    Probe Interval (seconds)
                    <input
                      type="number"
                      min={10}
                      max={3600}
                      value={intervalSeconds}
                      onChange={(e) => setIntervalSeconds(Number(e.target.value))}
                    />
                  </label>
                  {formError && <p className="form-error">{formError}</p>}
                  <button className="btn-primary" type="submit" disabled={submitting}>
                    {submitting ? 'Adding...' : 'Add Monitored Target'}
                  </button>
                </form>
              </div>

              <div className="card">
                <h2>Recent Incidents</h2>
                {overview.recent_incidents.length === 0 ? (
                  <p className="muted">No incidents recorded. All monitored targets are stable.</p>
                ) : (
                  <ul className="incident-list">
                    {overview.recent_incidents.map((inc) => (
                      <li key={inc.id} className="incident-item">
                        <div className="incident-top">
                          <strong>{inc.target_name}</strong>
                          <span className={`pill pill-${inc.status.toLowerCase()}`}>
                            {inc.status}
                          </span>
                        </div>
                        <p>{inc.summary}</p>
                        <small className="muted">
                          Started {new Date(inc.started_at).toLocaleString()}
                          {inc.resolved_at
                            ? ` • Resolved ${new Date(inc.resolved_at).toLocaleString()}`
                            : ''}
                        </small>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </section>
          </>
        )
      )}
    </div>
  );
}
