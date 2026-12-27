import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PageHead } from "@/components/layout/page-head";
import { TopBar } from "@/components/layout/top-bar";
import { ClicksPanel } from "./clicks-panel";
import { RangePicker } from "./range-picker";

export function AnalyticsPage({ search }: { search?: ReactNode }) {
  const { t } = useTranslation("analytics");
  return (
    <>
      <TopBar>{search}</TopBar>
      <div className="page-scroll">
        <PageHead kicker={t("page.kicker")} title={t("page.title")} description={t("page.subtitle")} aside={<RangePicker />} />
        <ClicksPanel />
      </div>
    </>
  );
}
