import { ArrowDownUp } from "lucide-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { type StatusFilter, useLinksUIStore } from "../stores/links-ui-store";

const FILTERS: StatusFilter[] = ["all", "active", "expired", "disabled"];

export function LinksFilterBar({ counts }: { counts: Record<StatusFilter, number> }) {
  const { t } = useTranslation("links");
  const status = useLinksUIStore((s) => s.status);
  const setStatus = useLinksUIStore((s) => s.setStatus);
  const sort = useLinksUIStore((s) => s.sort);
  const toggleSort = useLinksUIStore((s) => s.toggleSort);

  return (
    <div className="flex items-stretch border-b text-sm uppercase">
      <div role="group" aria-label={t("filters.label")} className="flex">
        {FILTERS.map((f) => (
          <button
            key={f}
            type="button"
            aria-pressed={status === f}
            onClick={() => setStatus(f)}
            className={cn(
              "flex h-12 items-center gap-2.5 border-r px-6 uppercase",
              status === f ? "bg-graphite text-white" : "hover:bg-stone",
            )}
          >
            {t(`filters.${f}`)}
            <span className={cn("font-mono text-xs", status === f ? "text-graphite-muted" : "text-ink-muted")}>
              {counts[f]}
            </span>
          </button>
        ))}
      </div>
      <button type="button" onClick={toggleSort} className="ml-auto flex items-center gap-2.5 border-l px-6 uppercase hover:bg-stone">
        <ArrowDownUp className="size-4" aria-hidden="true" />
        <span className="text-ink-muted">{t("sort.label")}</span>
        {t(`sort.${sort}`)}
      </button>
    </div>
  );
}
