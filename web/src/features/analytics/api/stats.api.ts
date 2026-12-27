import { api, isApiError } from "@/lib/api-client";
import { type Bucket, type ClickStats, DIMENSIONS, type StatsQuery } from "./types";

/** The answer of an API from before periods and filters: ?days=, a daily series, four breakdowns. */
type LegacyStats = {
  total: number;
  unique: number;
  daily: { date: string; clicks: number }[];
  referrers?: Bucket[];
  countries?: Bucket[];
  devices?: Bucket[];
  browsers?: Bucket[];
};

/**
 * Reads either answer. The web app and the API deploy separately, so for a
 * while a new dashboard can talk to an older API: it shows that API's daily
 * numbers instead of failing. The older API ignores filters, and shows
 * "Direct" and "Unknown" as names rather than empty ones.
 */
function normalize(raw: ClickStats | LegacyStats): ClickStats {
  if ("timeseries" in raw && Array.isArray(raw.timeseries)) return raw;
  const old = raw as LegacyStats;
  const daily = old.daily ?? [];
  return {
    interval: "30d",
    granularity: "day",
    start: daily[0]?.date ?? new Date().toISOString(),
    end: new Date().toISOString(),
    timezone: "UTC",
    clicks: old.total ?? 0,
    unique: old.unique ?? 0,
    previous: null,
    timeseries: daily.map((d) => ({ start: d.date, clicks: d.clicks, unique: 0 })),
    previous_timeseries: null,
    breakdowns: { referrer: old.referrers, country: old.countries, device: old.devices, browser: old.browsers },
  };
}

/** The browser's time zone, so days and hours start where the user is. */
const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

/**
 * Click stats for all links, or one when code is set. A server without
 * ClickHouse has no stats routes: that 404 comes back as null, and the UI
 * says stats aren't recorded.
 */
export async function fetchStats({ code, interval, filters = {}, limit }: StatsQuery, signal?: AbortSignal): Promise<ClickStats | null> {
  const path = code ? `/links/${encodeURIComponent(code)}/stats` : "/stats";
  const params = new URLSearchParams({ interval });
  // Older APIs read days=, and only 7, 30 or 90.
  if (interval === "7d" || interval === "30d" || interval === "90d") params.set("days", interval.slice(0, -1));
  if (timeZone) params.set("tz", timeZone);
  if (limit) params.set("limit", String(limit));
  for (const d of DIMENSIONS) {
    const v = filters[d];
    if (v) params.set(d, v);
  }
  try {
    return normalize(await api<ClickStats | LegacyStats>(`${path}?${params}`, { signal }));
  } catch (err) {
    if (isApiError(err) && err.status === 404) return null;
    throw err;
  }
}
