/** The periods stats cover, ending now. */
export const INTERVALS = ["24h", "7d", "30d", "90d", "1y", "all"] as const;
export type Interval = (typeof INTERVALS)[number];

/** What clicks can be grouped and filtered by. */
export const DIMENSIONS = [
  "country",
  "city",
  "region",
  "continent",
  "referrer",
  "device",
  "browser",
  "os",
  "trigger",
  "link",
  "destination",
] as const;
export type Dimension = (typeof DIMENSIONS)[number];

/** The filter value for clicks with no value, such as no referrer. */
export const NONE = "(none)";

/** One row of a breakdown. name is the stored value: a country code, a host, a code; empty for none. */
export type Bucket = { name: string; clicks: number };

export type Totals = { clicks: number; unique: number };

/** One step of the time series: an hour, day or month starting at start. */
export type Point = Totals & { start: string };

/** GET /stats and GET /links/{code}/stats. Bots are left out. */
export type ClickStats = Totals & {
  interval: Interval;
  granularity: "hour" | "day" | "month";
  start: string;
  end: string;
  timezone: string;
  /** The same length of time just before start; null for all time. */
  previous: Totals | null;
  /** Oldest first, empty steps included. */
  timeseries: Point[];
  /** As many steps as timeseries, the same number of steps earlier; null for all time. */
  previous_timeseries: Point[] | null;
  /** link is missing for one link's stats. */
  breakdowns: Partial<Record<Dimension, Bucket[]>>;
};

export type Filters = Partial<Record<Dimension, string>>;

export type StatsQuery = {
  /** One link's stats; all links when omitted. */
  code?: string;
  interval: Interval;
  filters?: Filters;
  /** Rows per breakdown; the API's default is 10. */
  limit?: number;
};
