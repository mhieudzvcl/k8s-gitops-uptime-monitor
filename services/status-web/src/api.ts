import { CreateTargetPayload, StatusOverview, Target, TargetChecksResponse } from './types';

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '';

export async function fetchStatusOverview(): Promise<StatusOverview> {
  const response = await fetch(`${API_BASE}/api/v1/status`, {
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) {
    throw new Error(`Status API returned HTTP ${response.status}`);
  }
  return (await response.json()) as StatusOverview;
}

export async function fetchTargetChecks(targetId: number, limit = 24): Promise<TargetChecksResponse> {
  const response = await fetch(`${API_BASE}/api/v1/targets/${targetId}/checks?limit=${limit}`, {
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) {
    throw new Error(`Checks API returned HTTP ${response.status}`);
  }
  return (await response.json()) as TargetChecksResponse;
}

export async function createTarget(payload: CreateTargetPayload): Promise<Target> {
  const response = await fetch(`${API_BASE}/api/v1/targets`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? `Failed to create target (HTTP ${response.status})`);
  }
  return (await response.json()) as Target;
}

export async function deleteTarget(id: number): Promise<void> {
  const response = await fetch(`${API_BASE}/api/v1/targets/${id}`, {
    method: 'DELETE',
  });
  if (!response.ok && response.status !== 204) {
    throw new Error(`Failed to delete target (HTTP ${response.status})`);
  }
}
