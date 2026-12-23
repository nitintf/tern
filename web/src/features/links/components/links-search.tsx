import { useLocation, useNavigate } from "@tanstack/react-router";
import { Search } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useLinksUIStore } from "../stores/links-ui-store";

/** The top bar's search box. Typing anywhere takes you to the links list. */
export function LinksSearch() {
  const { t } = useTranslation("links");
  const search = useLinksUIStore((s) => s.search);
  const setSearch = useLinksUIStore((s) => s.setSearch);
  const navigate = useNavigate();
  const { pathname } = useLocation();

  return (
    <label className="flex flex-1 items-center gap-3 px-6 text-ink-muted">
      <Search className="size-[18px]" aria-hidden="true" />
      <span className="sr-only">{t("search.label")}</span>
      <input
        type="search"
        value={search}
        onChange={(e) => {
          setSearch(e.target.value);
          if (pathname !== "/links") void navigate({ to: "/links" });
        }}
        placeholder={t("search.placeholder")}
        className="h-[58px] min-w-0 flex-1 bg-transparent text-[15px] text-ink outline-none placeholder:text-ink-muted"
      />
    </label>
  );
}
