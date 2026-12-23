/** One row of a breakdown, such as a referrer and its clicks. */
export type Bucket = { name: string; clicks: number };

/**
 * Click stats for a period, as GET /stats and GET /links/{code}/stats
 * will return them. The API doesn't serve these yet; see stats.api.ts.
 */
export type ClickStats = {
  total: number;
  unique: number;
  /** One entry per day, oldest first, days without clicks included. */
  daily: { date: string; clicks: number }[];
  referrers: Bucket[];
  countries: Bucket[];
  devices: Bucket[];
  browsers: Bucket[];
};

export type StatsScope = { code?: string; days: number };
