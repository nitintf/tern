import { ArrowDownUp } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { type StatusFilter, useLinksUIStore } from "../stores/links-ui-store";

const FILTERS: StatusFilter[] = ["all", "active", "expired", "disabled"];

export function LinksFilterBar({ counts }: { counts: Record<StatusFilter, number> }) {
  const { t } = useTranslation("links");
  const status = useLinksUIStore((s) => s.status);
  const setStatus = useLinksUIStore((s) => s.setStatus);
  const sort = useLinksUIStore((s) => s.sort);
  const toggleSort = useLinksUIStore((s) => s.toggleSort);

  return (
    <div className="flex flex-wrap items-center gap-3 border-b px-8 py-4">
      <ToggleGroup
        type="single"
        variant="outline"
        value={status}
        onValueChange={(v) => v && setStatus(v as StatusFilter)}
        aria-label={t("filters.label")}
      >
        {FILTERS.map((f) => (
          <ToggleGroupItem key={f} value={f} className="h-10! gap-2.5 px-4! text-[13px]!">
            {t(`filters.${f}`)}
            <span className="font-mono text-xs opacity-60">{counts[f]}</span>
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <Button variant="outline" size="sm" onClick={toggleSort} className="ml-auto">
        <ArrowDownUp aria-hidden="true" />
        <span className="text-ink-muted">{t("sort.label")}</span>
        {t(`sort.${sort}`)}
      </Button>
    </div>
  );
}
