import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { RANGES, useRangeStore } from "../stores/range-store";

export function RangePicker() {
  const { t } = useTranslation();
  const days = useRangeStore((s) => s.days);
  const setDays = useRangeStore((s) => s.setDays);
  return (
    <div role="group" aria-label={t("range.label")} className="flex border bg-canvas text-sm uppercase">
      {RANGES.map((d) => (
        <button
          key={d}
          type="button"
          aria-pressed={days === d}
          onClick={() => setDays(d)}
          className={cn("h-11 px-5 uppercase [&+&]:border-l", days === d ? "bg-graphite text-white" : "hover:bg-stone")}
        >
          {t("range.days", { count: d })}
        </button>
      ))}
    </div>
  );
}
