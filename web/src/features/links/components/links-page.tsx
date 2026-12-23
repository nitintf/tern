import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ErrorState } from "@/components/layout/error-state";
import { PageHead } from "@/components/layout/page-head";
import { TopBar } from "@/components/layout/top-bar";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api-errors";
import { SHORT_DOMAIN } from "@/lib/config";
import { linksInfiniteQueryOptions } from "../api/queries";
import { useLinksUIStore } from "../stores/links-ui-store";
import { countByStatus, filterLinks } from "../utils/filter";
import { FirstLinkPanel } from "./first-link-panel";
import { LinksEmpty } from "./links-empty";
import { LinksFilterBar } from "./links-filter-bar";
import { LinksSearch } from "./links-search";
import { LinksTable, LinksTableSkeleton } from "./links-table";

export function LinksPage() {
  const { t } = useTranslation("links");
  const query = useInfiniteQuery(linksInfiniteQueryOptions());
  const { search, status, sort } = useLinksUIStore();

  const all = query.data?.pages.flatMap((p) => p.links) ?? [];
  const counts = countByStatus(all);
  const shown = filterLinks(all, status, search, sort);
  const more = query.hasNextPage ? "+" : "";

  if (query.isSuccess && all.length === 0) {
    return (
      <>
        <TopBar>
          <LinksSearch />
        </TopBar>
        <div className="page-scroll">
          <FirstLinkPanel />
        </div>
      </>
    );
  }

  const stats = [
    { label: t("stats.total"), value: `${counts.all}${more}` },
    { label: t("stats.active"), value: `${counts.active}${more}` },
    { label: t("stats.disabled"), value: `${counts.disabled}${more}` },
  ];

  return (
    <>
      <TopBar>
        <LinksSearch />
      </TopBar>
      <div className="page-scroll">
        <PageHead
          kicker={t("page.kicker")}
          title={t("page.title")}
          description={t("page.subtitle", { domain: SHORT_DOMAIN })}
          aside={
            <dl className="grid min-w-[360px] grid-cols-3 border bg-canvas" title={more ? t("stats.more") : undefined}>
              {stats.map((s) => (
                <div key={s.label} className="flex flex-col gap-1 px-5 py-4 [&+&]:border-l">
                  <dt className="text-xs uppercase text-ink-muted">{s.label}</dt>
                  <dd className="text-[32px] leading-10 font-light tracking-[-1px]">{s.value}</dd>
                </div>
              ))}
            </dl>
          }
        />
        <LinksFilterBar counts={counts} />

        {query.isPending && <LinksTableSkeleton />}
        {query.isError && (
          <ErrorState message={errorMessage(query.error, t, "links")} onRetry={() => void query.refetch()} />
        )}
        {query.isSuccess && (shown.length ? <LinksTable links={shown} /> : <LinksEmpty />)}

        {query.isSuccess && (
          <div className="flex items-center justify-between gap-4 px-8 py-5 text-sm text-ink-muted">
            <span>{t("table.showing", { count: shown.length })}</span>
            {query.hasNextPage ? (
              <Button variant="outline" size="sm" disabled={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
                {query.isFetchingNextPage ? t("table.loadingMore") : t("table.loadMore")}
              </Button>
            ) : (
              <span>{t("table.allLoaded")}</span>
            )}
          </div>
        )}
      </div>
    </>
  );
}
