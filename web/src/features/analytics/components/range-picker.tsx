import { CalendarDays } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { INTERVALS, type Interval } from "../api/types";
import { useRangeStore } from "../stores/range-store";

/** The period every chart and card on the page covers. */
export function RangePicker() {
  const { t } = useTranslation("analytics");
  const interval = useRangeStore((s) => s.interval);
  const setInterval = useRangeStore((s) => s.setInterval);
  return (
    <Select value={interval} onValueChange={(v) => setInterval(v as Interval)}>
      <SelectTrigger aria-label={t("common:range.label")} className="min-w-[200px] gap-2.5">
        <CalendarDays className="size-4 text-ink-muted" aria-hidden="true" />
        <SelectValue />
      </SelectTrigger>
      <SelectContent align="end">
        {INTERVALS.map((iv) => (
          <SelectItem key={iv} value={iv}>
            {t(`interval.long.${iv}`)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
