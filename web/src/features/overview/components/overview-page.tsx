import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { KpiRow } from "@/components/layout/kpi-row";
import { PageHead } from "@/components/layout/page-head";
import { TopBar } from "@/components/layout/top-bar";
import { Skeleton } from "@/components/ui/skeleton";
import { ClicksPanel, RangePicker, statsQueryOptions, useRangeStore } from "@/features/analytics";
import { useCurrentUser } from "@/features/auth";
import { FirstLinkPanel, linksInfiniteQueryOptions, LinksSearch } from "@/features/links";
import { RecentLinks } from "./recent-links";

const num = new Intl.NumberFormat();

function greetingKey(hour: number) {
  if (hour < 12) return "greeting.morning";
  if (hour < 18) return "greeting.afternoon";
  return "greeting.evening";
}

export function OverviewPage() {
  const { t } = useTranslation(["overview", "analytics"]);
  const user = useCurrentUser();
  const days = useRangeStore((s) => s.days);
  const links = useInfiniteQuery(linksInfiniteQueryOptions());
  const stats = useQuery(statsQueryOptions({ days }));

  const all = links.data?.pages.flatMap((p) => p.links) ?? [];
  const local = user.email.split("@")[0] ?? "";
  const name = local.charAt(0).toUpperCase() + local.slice(1);
  const more = links.hasNextPage ? "+" : "";

  if (links.isSuccess && all.length === 0) {
    return (
      <>
        <TopBar>
          <LinksSearch />
        </TopBar>
        <div className="page-scroll">
          <FirstLinkPanel name={name} />
        </div>
      </>
    );
  }

  const since = Date.now() - days * 24 * 60 * 60 * 1000;
  const created = all.filter((l) => new Date(l.created_at).getTime() >= since).length;
  const active = all.filter((l) => l.status === "active").length;

  return (
    <>
      <TopBar>
        <LinksSearch />
      </TopBar>
      <div className="page-scroll">
        <PageHead
          kicker={t("kicker")}
          title={`${t(greetingKey(new Date().getHours()))}, ${name}`}
          description={t("subtitle", { count: days })}
          aside={<RangePicker />}
        />
        {links.isPending ? (
          <Skeleton className="h-[146px] w-full border-b" />
        ) : (
          <KpiRow
            items={[
              {
                label: t("analytics:kpi.clicks"),
                value: stats.data ? num.format(stats.data.total) : "—",
                note: t("analytics:kpi.rangeNote", { count: days }),
              },
              { label: t("kpi.active"), value: `${active}${more}`, note: t("kpi.activeNote", { count: all.length }) },
              { label: t("kpi.created"), value: `${created}${more}`, note: t("kpi.createdNote", { count: days }) },
            ]}
          />
        )}
        <ClicksPanel breakdowns={["referrers", "countries"]} />
        {all.length > 0 && <RecentLinks links={all.slice(0, 5)} />}
      </div>
    </>
  );
}
