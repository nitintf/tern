import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ErrorState } from "@/components/layout/error-state";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api-errors";
import { statsQueryOptions } from "../api/queries";
import { useRangeStore } from "../stores/range-store";
import { BreakdownList } from "./breakdown-list";
import { ClickChart } from "./click-chart";
import { StatsUnavailable } from "./stats-unavailable";

type Breakdown = "referrers" | "countries" | "devices" | "browsers";

type Props = {
  /** One link's stats; all links when omitted. */
  code?: string;
  /** Which breakdowns to show under the chart. */
  breakdowns?: Breakdown[];
};

const num = new Intl.NumberFormat();

/** The daily clicks chart and breakdowns for the picked range. */
export function ClicksPanel({ code, breakdowns = ["referrers", "countries", "devices"] }: Props) {
  const { t } = useTranslation("analytics");
  const days = useRangeStore((s) => s.days);
  const query = useQuery(statsQueryOptions({ code, days }));

  if (query.isPending) {
    return (
      <div className="flex flex-col gap-4 border-b p-8" aria-busy="true">
        <Skeleton className="h-5 w-48" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }
  if (query.isError) {
    return <ErrorState message={errorMessage(query.error, t, "analytics")} onRetry={() => void query.refetch()} />;
  }
  const stats = query.data;
  if (!stats) return <StatsUnavailable />;

  const total = num.format(stats.total);
  return (
    <>
      <section aria-labelledby="clicks-title" className="border-b">
        <div className="flex min-h-14 items-center gap-4 border-b px-8">
          <h2 id="clicks-title" className="text-[15px] uppercase tracking-[0.02em]">{t("chart.title")}</h2>
          <span className="text-[13px] text-ink-muted">
            {code ? t("chart.totalLink", { total }) : t("chart.totalAll", { total })}
          </span>
        </div>
        <ClickChart daily={stats.daily} />
      </section>
      <div className="grid border-b" style={{ gridTemplateColumns: `repeat(${breakdowns.length}, minmax(0, 1fr))` }}>
        {breakdowns.map((b) => (
          <BreakdownList key={b} title={t(`breakdown.${b}`)} buckets={stats[b].slice(0, 5)} />
        ))}
      </div>
    </>
  );
}
