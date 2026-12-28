// Types and calls of the API of peergate (internal/api).

export type Role = "viewer" | "operator";
export type Me = { name: string; role: Role; version: string };

export type Problem = "" | "unreachable" | "token_rejected" | "bad_answer" | "not_configured";
export type Source = { synced: string | null; problem: Problem };

export type SiteState = "up" | "degraded" | "down" | "empty";
export type Gateway = { id: string; name: string; connected: boolean; last_seen: string };
export type Site = {
  id: string;
  name: string;
  state: SiteState;
  networks: { name: string; address: string; enabled: boolean }[];
  gateways: Gateway[];
};
export type Device = {
  id: string;
  name: string;
  hostname: string;
  ip: string;
  os: string;
  version: string;
  connected: boolean;
  last_seen: string;
  login_expired: boolean;
  missing: boolean; // offline, but usually connected
  roles: string[];
  gateway_of: string[];
  groups: string[];
};
export type Endpoint = { kind: "role" | "gateway" | "site" | "group" | "resource"; name: string };
export type Rule = {
  name: string;
  description: string;
  enabled: boolean;
  drop: boolean;
  both_ways: boolean;
  from: Endpoint[];
  to: Endpoint[];
  protocol: string;
  ports: string[];
};
export type Page<T> = { source: Source; total: number; items: T[] };
export type Status = {
  source: Source;
  devices: { total: number; connected: number; missing: number };
  sites: Record<SiteState, number>;
  problems: number;
};
export type DeviceDetails = {
  source: Source;
  device: Device;
  reaches: Rule[];
  reached_by: Rule[];
  history: { time: string; connected: boolean }[];
};
export type SiteDetails = { source: Source; site: Site; access: Rule[] };

export type FailoverProblem =
  | "unreadable"
  | "not_active"
  | "backup_none"
  | "backup_old"
  | "backup_failed"
  | "backup_shrunk"
  | "standby_none"
  | "standby_never_came"
  | "standby_late"
  | "standby_copy_old"
  | "standby_unreachable"
  | "cert_missing"
  | "cert_invalid"
  | "cert_expiring"
  | "standby_cert_invalid"
  | "standby_cert_expiring";
export type FailoverReport = {
  time: string;
  problems: FailoverProblem[];
  error: string;
  domain: string;
  active: boolean;
  backup: { newest: string | null; size: number; count: number; last_run: string | null; error: string };
  standby: { name: string; last_seen: string | null; copied: string | null; cert_expires: string | null };
  cert_expires: string | null;
};
export type Failover = { configured: boolean; report: FailoverReport | null };

export type HealthProblem = {
  id: number;
  object: string;
  name: string;
  severity: "critical" | "warning";
  since: string;
  closed: string | null;
} & ({ code: "netbird_unreadable"; detail: Exclude<Problem, ""> } | { code: FailoverProblem | "site_down" | "site_degraded" | "device_missing" | "disk_low" | "relay_down" | "alert_failed"; detail: string });
export type Health = { open: HealthProblem[]; closed: HealthProblem[] };

export type Relay = {
  configured: boolean;
  state: { time: string; error: string; active: number } | null;
  months: { month: string; sent: number; received: number }[];
};

/** An error with a code of internal/api, or "offline" if there was no answer. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status = 0,
  ) {
    super(code);
  }
}

async function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal, poll = false): Promise<T> {
  let response: Response;
  try {
    const init: RequestInit = { method };
    if (signal) init.signal = signal;
    if (body !== undefined) {
      init.body = JSON.stringify(body);
      init.headers = { "Content-Type": "application/json" };
    }
    // Such requests do not keep the session alive.
    if (poll) init.headers = { "Peergate-Poll": "1" };
    response = await fetch(`/api/v1/${path}`, init);
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError("offline");
  }
  if (response.status === 204) return undefined as T;
  const data = await response.json().catch(() => undefined);
  if (!response.ok) throw new ApiError(data?.error?.code ?? "internal", response.status);
  if (data === undefined) throw new ApiError("internal", response.status);
  return data as T;
}

export const get = <T>(path: string, signal?: AbortSignal, poll = false) => call<T>("GET", path, undefined, signal, poll);
export const login = (name: string, password: string) => call<Me>("POST", "login", { name, password });
export const logout = () => call<void>("POST", "logout");
