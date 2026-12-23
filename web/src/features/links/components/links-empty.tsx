import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { useLinksUIStore } from "../stores/links-ui-store";

/** No loaded link matches the search or status filter. */
export function LinksEmpty() {
  const { t } = useTranslation("links");
  const resetFilters = useLinksUIStore((s) => s.resetFilters);
  return (
    <div className="pinstripe flex flex-col items-start gap-5 border-b px-8 py-16">
      <p className="kicker">{t("empty.filteredKicker")}</p>
      <h2 className="max-w-[520px] text-[26px] leading-[33.8px] tracking-[-0.52px]">{t("empty.filteredTitle")}</h2>
      <Button variant="outline" onClick={resetFilters}>
        {t("empty.clearFilters")}
      </Button>
    </div>
  );
}
