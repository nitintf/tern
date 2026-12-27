import { X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { DIMENSIONS, NONE } from "../api/types";
import { useStatsFilters } from "../hooks/use-stats-filters";
import { BucketIcon, bucketLabel } from "../utils/labels";

/** The active filters as removable chips, and "Clear all". Nothing when none is set. */
export function FilterChips() {
  const { t } = useTranslation("analytics");
  const { filters, toggle, clear } = useStatsFilters();
  const active = DIMENSIONS.filter((d) => filters[d] !== undefined);
  if (active.length === 0) return null;
  return (
    <div className="flex flex-wrap items-center gap-2" aria-label={t("filter.label")} role="group">
      {active.map((d) => {
        const raw = filters[d]!;
        const name = raw === NONE ? "" : raw;
        const label = bucketLabel(d, name, t);
        return (
          <span key={d} className="inline-flex h-10 items-center border bg-white text-sm">
            <span className="flex h-full items-center border-r bg-mist px-3 text-xs uppercase text-ink-muted">{t(`dimension.${d}`)}</span>
            <span className="flex items-center gap-2 px-3">
              <BucketIcon d={d} name={name} />
              <span className="max-w-[240px] truncate">{label}</span>
            </span>
            <button
              type="button"
              onClick={() => toggle(d)}
              aria-label={t("filter.remove", { value: label })}
              className="flex h-full w-9 items-center justify-center border-l hover:bg-stone"
            >
              <X className="size-3.5" aria-hidden="true" />
            </button>
          </span>
        );
      })}
      <Button variant="link" size="sm" onClick={clear} className="text-ink-muted">
        {t("filter.clear")}
      </Button>
    </div>
  );
}
