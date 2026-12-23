import { api } from "@/lib/api-client";
import type { Connection, Session } from "./types";

export const listSessions = (signal?: AbortSignal) =>
  api<{ sessions: Session[] }>("/auth/sessions", { signal }).then((r) => r.sessions);

export const revokeSession = (id: string) =>
  api<void>(`/auth/sessions/${encodeURIComponent(id)}`, { method: "DELETE" });

export const listConnections = (signal?: AbortSignal) =>
  api<{ connections: Connection[] }>("/auth/connections", { signal }).then((r) => r.connections);

export const disconnectProvider = (provider: string) =>
  api<void>(`/auth/connections/${encodeURIComponent(provider)}`, { method: "DELETE" });

/**
 * Where to send the browser to link a provider. A full-page navigation:
 * the provider's page opens, then the API sends the browser back to
 * /settings with ?connected= or ?connect_error=.
 */
export const connectUrl = (provider: string) => `/api/auth/${encodeURIComponent(provider)}/connect`;
