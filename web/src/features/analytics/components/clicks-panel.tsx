import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ErrorState } from "@/components/layout/error-state";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";
import { statsQueryOptions } from "../api/queries";
import type { Dimension, StatsQuery } from "../api/types";
import { useStatsFilters } from "../hooks/use-stats-filters";
import { useRangeStore } from "../stores/range-store";
import { BreakdownCard, type CardTab } from "./breakdown-card";
import { MetricChart } from "./metric-chart";
import { StatsToolbar } from "./stats-toolbar";
import { StatsUnavailable } from "./stats-unavailable";

/** The breakdown cards a panel can show. */
export type Card = "locations" | "devices" | "referrers" | "links";

type Props = {
  /** One link's stats; all links when omitted. */
  code?: string;
  /** Which cards to show under the chart. */
  cards?: Card[];
  /** Show the period picker in the toolbar; false when the page head has one. */
  range?: boolean;
};

/**
 * The chart and breakdown cards for the picked period and the filters in
 * the URL. Clicking a row in a card filters everything by it.
 */
export function ClicksPanel({ code, cards = ["locations", "devices", "referrers", "links"], range = true }: Props) {
  const { t } = useTranslation("analytics");
  const interval = useRangeStore((s) => s.interval);
  const { filters } = useStatsFilters();
  const query: StatsQuery = { code, interval, filters };
  const stats = useQuery(statsQueryOptions(query));

  if (stats.isPending) {
    return (
      <div className="flex flex-col gap-6 p-8" aria-busy="true">
        <Skeleton className="h-10 w-80" />
        <Skeleton className="h-[440px] w-full" />
        <div className="grid gap-6 md:grid-cols-2">
          <Skeleton className="h-[420px]" />
          <Skeleton className="h-[420px]" />
        </div>
      </div>
    );
  }
  if (stats.isError) {
    return <ErrorState message={errorMessage(stats.error, t, "analytics")} onRetry={() => void stats.refetch()} />;
  }
  const data = stats.data;
  if (!data) return <StatsUnavailable />;

  const tabs: Record<Card, CardTab[]> = {
    locations: [
      { d: "country", label: t("dimension.country") },
      { d: "city", label: t("dimension.city") },
      { d: "region", label: t("dimension.region") },
      { d: "continent", label: t("dimension.continent") },
    ],
    devices: [
      { d: "device", label: t("dimension.device") },
      { d: "browser", label: t("dimension.browser") },
      { d: "os", label: t("dimension.os") },
      { d: "trigger", label: t("dimension.trigger") },
    ],
    referrers: [{ d: "referrer", label: t("dimension.referrer") }],
    links: code
      ? [{ d: "destination", label: t("dimension.destination") }]
      : [
          { d: "link", label: t("dimension.link") },
          { d: "destination", label: t("dimension.destination") },
        ],
  };

  const dimensions: Dimension[] = cards.flatMap((c) => tabs[c].map((x) => x.d));

  return (
    <div className="flex flex-col gap-6 p-8">
      <StatsToolbar query={query} dimensions={dimensions} range={range} />
      <div
        className={cn("flex flex-col gap-6 transition-opacity", stats.isPlaceholderData && "opacity-60")}
        aria-busy={stats.isPlaceholderData}
      >
        <MetricChart stats={data} />
        <div className={cn("grid gap-6", code ? "2xl:grid-cols-2" : "lg:grid-cols-2")}>
          {cards.map((c) => (
            <BreakdownCard key={c} title={t(`card.${c}`)} tabs={tabs[c]} stats={data} query={query} />
          ))}
        </div>
      </div>
    </div>
  );
}
