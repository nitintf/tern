import { useTranslation } from "react-i18next";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import type { Dimension, StatsQuery } from "../api/types";
import { useRangeStore } from "../stores/range-store";
import { FilterChips } from "./filter-bar";
import { FilterMenu } from "./filter-menu";
import { RangePicker } from "./range-picker";

/** Above the chart: Filter, the period, compare, and the filters in use. */
export function StatsToolbar({ query, dimensions, range = true }: { query: StatsQuery; dimensions: Dimension[]; range?: boolean }) {
  const { t } = useTranslation("analytics");
  const compare = useRangeStore((s) => s.compare);
  const setCompare = useRangeStore((s) => s.setCompare);
  const all = query.interval === "all";
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <FilterMenu query={query} dimensions={dimensions} />
        {range && <RangePicker />}
        <div className="ml-auto flex items-center gap-2.5" title={all ? t("chart.noPrevious") : undefined}>
          <Switch id="stats-compare" checked={compare && !all} disabled={all} onCheckedChange={setCompare} />
          <Label htmlFor="stats-compare" className="text-[13px] normal-case">
            {t("chart.compare")}
          </Label>
        </div>
      </div>
      <FilterChips />
    </div>
  );
}
