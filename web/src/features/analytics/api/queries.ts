import { queryOptions } from "@tanstack/react-query";
import { fetchStats } from "./stats.api";
import type { StatsScope } from "./types";

export const analyticsKeys = {
  all: ["analytics"] as const,
  stats: ({ code, days }: StatsScope) => [...analyticsKeys.all, "stats", code ?? "all", days] as const,
};

/** Click stats for a scope. Data is null while the API has no stats. */
export const statsQueryOptions = (scope: StatsScope) =>
  queryOptions({
    queryKey: analyticsKeys.stats(scope),
    queryFn: ({ signal }) => fetchStats(scope, signal),
    staleTime: 60_000,
  });
