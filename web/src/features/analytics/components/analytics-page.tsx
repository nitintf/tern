import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { KpiRow } from "@/components/layout/kpi-row";
import { PageHead } from "@/components/layout/page-head";
import { TopBar } from "@/components/layout/top-bar";
import { statsQueryOptions } from "../api/queries";
import { useRangeStore } from "../stores/range-store";
import { ClicksPanel } from "./clicks-panel";
import { RangePicker } from "./range-picker";

const num = new Intl.NumberFormat();

/** The headline numbers for the range; dashes until stats exist. */
export function StatsKpis({ code }: { code?: string }) {
  const { t } = useTranslation("analytics");
  const days = useRangeStore((s) => s.days);
  const { data } = useQuery(statsQueryOptions({ code, days }));
  const unique = data && data.total ? Math.round((data.unique / data.total) * 100) : null;
  return (
    <KpiRow
      items={[
        { label: t("kpi.clicks"), value: data ? num.format(data.total) : "—", note: t("kpi.rangeNote", { count: days }) },
        {
          label: t("kpi.unique"),
          value: data ? num.format(data.unique) : "—",
          note: unique === null ? t("kpi.rangeNote", { count: days }) : t("kpi.uniqueNote", { percent: unique }),
        },
      ]}
    />
  );
}

export function AnalyticsPage({ search }: { search?: ReactNode }) {
  const { t } = useTranslation("analytics");
  return (
    <>
      <TopBar>{search}</TopBar>
      <div className="page-scroll">
        <PageHead kicker={t("page.kicker")} title={t("page.title")} description={t("page.subtitle")} aside={<RangePicker />} />
        <StatsKpis />
        <ClicksPanel breakdowns={["referrers", "countries", "devices", "browsers"]} />
      </div>
    </>
  );
}
