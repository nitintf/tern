import { useQuery } from "@tanstack/react-query";
import { Maximize2, Search, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { cn } from "@/lib/utils";
import { statsQueryOptions } from "../api/queries";
import { type Bucket, type ClickStats, type Dimension, NONE, type StatsQuery } from "../api/types";
import { useStatsFilters } from "../hooks/use-stats-filters";
import { shares } from "../utils/chart";
import { BucketIcon, bucketLabel } from "../utils/labels";

const num = new Intl.NumberFormat();

/** How many rows a card shows before "View all". */
const ROWS = 8;

type Show = "count" | "percent";

function Rows({ d, buckets, total, show, className }: { d: Dimension; buckets: Bucket[]; total: number; show: Show; className?: string }) {
  const { t } = useTranslation("analytics");
  const { filters, toggle } = useStatsFilters();
  const s = shares(
    buckets.map((b) => b.clicks),
    total,
  );
  if (buckets.length === 0) {
    return <p className="px-6 py-10 text-center text-sm text-ink-muted">{t(d === "city" || d === "region" ? "breakdown.emptyCity" : "breakdown.empty")}</p>;
  }
  return (
    <ul className={cn("flex flex-col gap-1 p-3", className)}>
      {buckets.map((b, i) => {
        const value = b.name || NONE;
        const on = filters[d] === value;
        const label = bucketLabel(d, b.name, t);
        return (
          <li key={value}>
            <button
              type="button"
              aria-pressed={on}
              title={on ? t("filter.remove", { value: label }) : t("filter.add", { value: label })}
              onClick={() => toggle(d, value)}
              className="group relative flex h-9 w-full items-center gap-2.5 overflow-hidden px-3 text-left text-sm outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
            >
              <span
                className={cn("absolute inset-y-0 left-0 transition-[width] duration-300", on ? "bg-coral/40" : "bg-coral/15 group-hover:bg-coral/25")}
                style={{ width: `${s[i]!.width}%` }}
                aria-hidden="true"
              />
              <span className="relative flex min-w-0 flex-1 items-center gap-2.5">
                <BucketIcon d={d} name={b.name} />
                <span className={cn("truncate", !b.name && "text-ink-muted")}>{label}</span>
                {on && <X className="size-3.5 flex-none" aria-hidden="true" />}
              </span>
              <span className="relative font-mono text-[13px] whitespace-nowrap">
                {show === "percent" ? `${s[i]!.percent}%` : num.format(b.clicks)}
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

/** Every row of one breakdown, up to the API's 100, with a search box. */
function ViewAll({ d, query, title, show, onClose }: { d: Dimension; query: StatsQuery; title: string; show: Show; onClose: () => void }) {
  const { t } = useTranslation("analytics");
  const all = useQuery(statsQueryOptions({ ...query, limit: 100 }));
  const [q, setQ] = useState("");
  const buckets = (all.data?.breakdowns[d] ?? []).filter((b) => bucketLabel(d, b.name, t).toLowerCase().includes(q.trim().toLowerCase()));
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex max-h-[80vh] flex-col sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="text-xs">{t("breakdown.allNote")}</DialogDescription>
        </DialogHeader>
        <div className="relative border-b p-3">
          <Search className="pointer-events-none absolute top-1/2 left-7 size-4 -translate-y-1/2 text-ink-muted" aria-hidden="true" />
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("breakdown.search", { dimension: title.toLowerCase() })}
            aria-label={t("breakdown.search", { dimension: title.toLowerCase() })}
            className="h-11 pl-11"
            autoFocus
          />
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">
          {all.isPending || all.isPlaceholderData ? (
            <div className="flex flex-col gap-2 p-4">
              {Array.from({ length: 6 }, (_, i) => (
                <Skeleton key={i} className="h-9 w-full" />
              ))}
            </div>
          ) : buckets.length === 0 && q ? (
            <p className="px-6 py-10 text-center text-sm text-ink-muted">{t("breakdown.noMatch")}</p>
          ) : (
            <Rows d={d} buckets={buckets} total={all.data?.clicks ?? 0} show={show} />
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

export type CardTab = { d: Dimension; label: string };

/**
 * One breakdown card: a title, tabs for its dimensions, a bar per row.
 * Clicking a row filters every chart and card by it. The rows show counts
 * or shares of the period's clicks.
 */
export function BreakdownCard({ title, tabs, stats, query }: { title: string; tabs: CardTab[]; stats: ClickStats; query: StatsQuery }) {
  const { t } = useTranslation("analytics");
  const [tab, setTab] = useState(tabs[0]!.d);
  const [show, setShow] = useState<Show>("count");
  const [open, setOpen] = useState(false);
  const cur = tabs.find((x) => x.d === tab) ?? tabs[0]!;
  const buckets = stats.breakdowns[cur.d] ?? [];

  return (
    <section aria-label={title} className="panel flex min-h-[420px] min-w-0 flex-col">
      <div className="flex min-h-13 items-center gap-3 border-b px-4 py-2.5">
        {tabs.length > 1 ? (
          <Tabs value={cur.d} onValueChange={(v) => setTab(v as Dimension)} className="min-w-0 overflow-x-auto [scrollbar-width:none]">
            <TabsList variant="line" aria-label={title}>
              {tabs.map((tb) => (
                <TabsTrigger key={tb.d} value={tb.d}>
                  {tb.label}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        ) : (
          <h3 className="px-2 text-xs uppercase">{cur.label}</h3>
        )}
        <ToggleGroup
          type="single"
          size="sm"
          value={show}
          onValueChange={(v) => v && setShow(v as Show)}
          variant="outline"
          aria-label={t("breakdown.show")}
          className="ml-auto flex-none"
        >
          <ToggleGroupItem value="count" aria-label={t("breakdown.count")} title={t("breakdown.count")} className="font-mono">
            123
          </ToggleGroupItem>
          <ToggleGroupItem value="percent" aria-label={t("breakdown.percent")} title={t("breakdown.percent")} className="font-mono">
            %
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
      <div className="flex-1">
        <Rows d={cur.d} buckets={buckets.slice(0, ROWS)} total={stats.clicks} show={show} />
      </div>
      {buckets.length > ROWS - 1 && (
        <div className="flex justify-center border-t p-2">
          <Button variant="ghost" size="sm" onClick={() => setOpen(true)}>
            <Maximize2 aria-hidden="true" />
            {t("breakdown.viewAll")}
          </Button>
        </div>
      )}
      {open && <ViewAll d={cur.d} query={query} title={cur.label} show={show} onClose={() => setOpen(false)} />}
    </section>
  );
}
