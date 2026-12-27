import { keepPreviousData, queryOptions } from "@tanstack/react-query";
import { fetchStats } from "./stats.api";
import { DIMENSIONS, type StatsQuery } from "./types";

export const analyticsKeys = {
  all: ["analytics"] as const,
  stats: ({ code, interval, filters = {}, limit }: StatsQuery) =>
    [...analyticsKeys.all, "stats", code ?? "all", interval, DIMENSIONS.map((d) => filters[d] ?? ""), limit ?? 0] as const,
};

/**
 * Click stats for a query. Data is null while the API has no stats. While
 * a new period or filter loads, the last answer stays on screen.
 */
export const statsQueryOptions = (q: StatsQuery) =>
  queryOptions({
    queryKey: analyticsKeys.stats(q),
    queryFn: ({ signal }) => fetchStats(q, signal),
    staleTime: 60_000,
    placeholderData: keepPreviousData,
  });
