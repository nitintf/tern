import { api, isApiError } from "@/lib/api-client";
import type { ClickStats, StatsScope } from "./types";

/**
 * Click stats for all links, or for one when code is set.
 *
 * The Go API doesn't count clicks yet, so these routes answer 404. That
 * comes back as null, and the UI says stats aren't recorded yet instead
 * of showing an error.
 */
export async function fetchStats({ code, days }: StatsScope, signal?: AbortSignal): Promise<ClickStats | null> {
  const path = code ? `/links/${encodeURIComponent(code)}/stats` : "/stats";
  try {
    return await api<ClickStats>(`${path}?days=${days}`, { signal });
  } catch (err) {
    if (isApiError(err) && err.status === 404) return null;
    throw err;
  }
}
