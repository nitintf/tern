import { ArrowDownRight, ArrowUpRight, ChartArea, ChartColumn, ChartLine, Table2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Line, XAxis, YAxis } from "recharts";
import { type ChartConfig, ChartContainer, ChartTooltip } from "@/components/ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { ClickStats, Point, Totals } from "../api/types";
import { useRangeStore } from "../stores/range-store";

type Metric = keyof Totals;
const METRICS: Metric[] = ["clicks", "unique"];
type Kind = "area" | "bar";
type View = "chart" | "table";

const num = new Intl.NumberFormat();
const compact = new Intl.NumberFormat(undefined, { notation: "compact" });

/** Formats a point's start for its granularity, in the time zone the API used. */
function formatters(stats: ClickStats) {
  const timeZone = stats.timezone;
  const long = {
    hour: new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", hour: "numeric", timeZone }),
    day: new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", year: "numeric", timeZone }),
    month: new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone }),
  }[stats.granularity];
  const short = {
    hour: new Intl.DateTimeFormat(undefined, { hour: "numeric", timeZone }),
    day: new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone }),
    month: new Intl.DateTimeFormat(undefined, { month: "short", year: "2-digit", timeZone }),
  }[stats.granularity];
  return { long: (p: Point) => long.format(new Date(p.start)), short: (p: Point) => short.format(new Date(p.start)) };
}

/** Change against the previous period, as a whole percent; null when there is nothing to compare. */
function change(now: number, before: number | undefined): number | null {
  if (before === undefined || before === 0) return null;
  return Math.round(((now - before) / before) * 100);
}

function Delta({ pct, before }: { pct: number | null; before?: number }) {
  const { t } = useTranslation("analytics");
  if (pct === null) return null;
  const up = pct >= 0;
  const Icon = up ? ArrowUpRight : ArrowDownRight;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "inline-flex items-center gap-0.5 px-1.5 py-0.5 font-mono text-xs",
            up ? "bg-[#dfe9df] text-[#1f5130]" : "bg-[#f6e3df] text-destructive",
          )}
        >
          <Icon className="size-3.5" aria-hidden="true" />
          <span className="sr-only">{up ? t("chart.up") : t("chart.down")}</span>
          {Math.abs(pct)}%
        </span>
      </TooltipTrigger>
      <TooltipContent>{t("chart.vsPrevious", { value: num.format(before ?? 0) })}</TooltipContent>
    </Tooltip>
  );
}

/** Coral for this period over grey for the one before; one is also solid and one dashed, so color is never the only cue. */
const config = {
  current: { label: "Current", color: "var(--tern-coral)" },
  previous: { label: "Previous", color: "#9a9c98" },
} satisfies ChartConfig;

type Row = { label: string; title: string; current: number; previous?: number; previousTitle?: string; point: Point };

function TooltipBody({ row, metric, compare }: { row: Row; metric: Metric; compare: boolean }) {
  const { t } = useTranslation("analytics");
  return (
    <div className="min-w-[220px] border border-ink bg-canvas text-sm">
      <div className="border-b px-3 py-2 text-xs uppercase text-ink-muted">{row.title}</div>
      <div className="flex flex-col gap-1.5 px-3 py-2.5">
        <span className="flex items-center gap-2">
          <span className="size-2.5 flex-none bg-coral" aria-hidden="true" />
          <span className="flex-1">{t(`kpi.${metric}`)}</span>
          <span className="font-mono">{num.format(row.current)}</span>
        </span>
        {metric === "clicks" && (
          <span className="flex items-center gap-2 text-ink-muted">
            <span className="size-2.5 flex-none" aria-hidden="true" />
            <span className="flex-1">{t("kpi.unique")}</span>
            <span className="font-mono">{num.format(row.point.unique)}</span>
          </span>
        )}
        {compare && row.previous !== undefined && (
          <span className="flex items-center gap-2 border-t pt-1.5 text-ink-muted">
            <span className="w-2.5 flex-none border-t-2 border-dashed border-[#9a9c98]" aria-hidden="true" />
            <span className="flex-1">{row.previousTitle}</span>
            <span className="font-mono">{num.format(row.previous)}</span>
          </span>
        )}
      </div>
    </div>
  );
}

/**
 * The period's clicks or unique visitors over time. The metric tabs carry
 * the totals and their change; the chart is an area or bars, and shows
 * the period before when compare is on. The same numbers are one click
 * away as a table.
 */
export function MetricChart({ stats }: { stats: ClickStats }) {
  const { t } = useTranslation("analytics");
  const [metric, setMetric] = useState<Metric>("clicks");
  const [kind, setKind] = useState<Kind>("area");
  const [view, setView] = useState<View>("chart");
  const compareOn = useRangeStore((s) => s.compare);
  const prev = stats.previous_timeseries;
  const compare = compareOn && !!prev;
  const fmt = formatters(stats);
  const data: Row[] = stats.timeseries.map((p, i) => ({
    label: fmt.short(p),
    title: fmt.long(p),
    current: p[metric],
    previous: prev?.[i]?.[metric],
    previousTitle: prev?.[i] ? fmt.long(prev[i]) : undefined,
    point: p,
  }));

  const tooltip = (
    <ChartTooltip
      cursor={kind === "area" ? { stroke: "var(--tern-ink)", strokeOpacity: 0.25 } : { fill: "var(--tern-ink)", fillOpacity: 0.05 }}
      content={({ active, payload }) => {
        const row = active ? (payload?.[0]?.payload as Row | undefined) : undefined;
        return row ? <TooltipBody row={row} metric={metric} compare={compare} /> : null;
      }}
    />
  );
  const grid = <CartesianGrid vertical={false} strokeDasharray="3 3" />;
  const xAxis = <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={10} minTickGap={32} className="font-mono" />;
  const yAxis = (
    <YAxis width={44} tickLine={false} axisLine={false} allowDecimals={false} tickFormatter={(v: number) => compact.format(v)} className="font-mono" />
  );

  return (
    <section aria-label={t("chart.title")} className="panel">
      <div className="flex flex-wrap items-stretch justify-between border-b">
        <Tabs value={metric} onValueChange={(v) => setMetric(v as Metric)}>
          <TabsList aria-label={t("chart.metric")} data-kpi="">
            {METRICS.map((m) => (
              <TabsTrigger key={m} value={m}>
                <span className="label-caps text-xs text-ink-muted">{t(`kpi.${m}`)}</span>
                <span className="flex items-center gap-3">
                  <span className="font-mono text-[32px] leading-none tracking-[-0.5px] text-ink">{num.format(stats[m])}</span>
                  <Delta pct={change(stats[m], stats.previous?.[m])} before={stats.previous?.[m]} />
                </span>
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        <div className="flex items-center gap-2 px-4 py-3">
          {view === "chart" && (
            <ToggleGroup type="single" value={kind} onValueChange={(v) => v && setKind(v as Kind)} variant="outline" aria-label={t("chart.type")}>
              <ToggleGroupItem value="area" aria-label={t("chart.area")} title={t("chart.area")}>
                <ChartArea className="size-4" aria-hidden="true" />
              </ToggleGroupItem>
              <ToggleGroupItem value="bar" aria-label={t("chart.bar")} title={t("chart.bar")}>
                <ChartColumn className="size-4" aria-hidden="true" />
              </ToggleGroupItem>
            </ToggleGroup>
          )}
          <ToggleGroup type="single" value={view} onValueChange={(v) => v && setView(v as View)} variant="outline" aria-label={t("chart.view")}>
            <ToggleGroupItem value="chart" aria-label={t("chart.asChart")} title={t("chart.asChart")}>
              <ChartLine className="size-4" aria-hidden="true" />
            </ToggleGroupItem>
            <ToggleGroupItem value="table" aria-label={t("chart.asTable")} title={t("chart.asTable")}>
              <Table2 className="size-4" aria-hidden="true" />
            </ToggleGroupItem>
          </ToggleGroup>
        </div>
      </div>

      {view === "chart" ? (
        <ChartContainer
          config={config}
          className="aspect-auto h-[340px] w-full px-4 pt-8 pb-4"
          aria-label={t("chart.summary", { metric: t(`kpi.${metric}`), total: num.format(stats[metric]), count: data.length })}
        >
          {kind === "area" ? (
            <AreaChart data={data} margin={{ top: 4, right: 16, left: 0, bottom: 0 }}>
              <defs>
                <linearGradient id="fill-current" x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0%" stopColor="var(--color-current)" stopOpacity={0.28} />
                  <stop offset="100%" stopColor="var(--color-current)" stopOpacity={0} />
                </linearGradient>
              </defs>
              {grid}
              {xAxis}
              {yAxis}
              {tooltip}
              {compare && (
                <Line
                  dataKey="previous"
                  type="monotone"
                  stroke="var(--color-previous)"
                  strokeWidth={2}
                  strokeDasharray="5 5"
                  dot={false}
                  activeDot={false}
                  isAnimationActive={false}
                />
              )}
              <Area
                dataKey="current"
                type="monotone"
                stroke="var(--color-current)"
                strokeWidth={2}
                fill="url(#fill-current)"
                activeDot={{ r: 5, strokeWidth: 2, stroke: "var(--tern-canvas)" }}
                isAnimationActive={false}
              />
            </AreaChart>
          ) : (
            <BarChart data={data} margin={{ top: 4, right: 16, left: 0, bottom: 0 }} barGap={2}>
              {grid}
              {xAxis}
              {yAxis}
              {tooltip}
              {compare && <Bar dataKey="previous" fill="var(--color-previous)" fillOpacity={0.45} radius={[4, 4, 0, 0]} isAnimationActive={false} />}
              <Bar dataKey="current" fill="var(--color-current)" radius={[4, 4, 0, 0]} isAnimationActive={false} />
            </BarChart>
          )}
        </ChartContainer>
      ) : (
        <div className="max-h-[380px] overflow-y-auto">
          <Table>
            <TableHeader className="sticky top-0 z-10 bg-[#f7f6f3]">
              <TableRow>
                <TableHead className="pl-6">{t(`granularity.${stats.granularity}`)}</TableHead>
                <TableHead className="text-right">{t("kpi.clicks")}</TableHead>
                <TableHead className={cn("text-right", !compare && "pr-6")}>{t("kpi.unique")}</TableHead>
                {compare && <TableHead className="pr-6 text-right">{t("chart.previous")}</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {data
                .map((row, i) => ({ row, key: stats.timeseries[i]!.start }))
                .reverse()
                .map(({ row, key }) => (
                  <TableRow key={key}>
                    <TableCell className="pl-6">{row.title}</TableCell>
                    <TableCell className="text-right font-mono">{num.format(row.point.clicks)}</TableCell>
                    <TableCell className={cn("text-right font-mono", !compare && "pr-6")}>{num.format(row.point.unique)}</TableCell>
                    {compare && <TableCell className="pr-6 text-right font-mono text-ink-muted">{num.format(row.previous ?? 0)}</TableCell>}
                  </TableRow>
                ))}
            </TableBody>
          </Table>
        </div>
      )}
      {compare && view === "chart" && (
        <div className="flex items-center gap-5 border-t px-6 py-3 text-xs text-ink-muted">
          <span className="flex items-center gap-2">
            <span className="h-0.5 w-4 bg-coral" aria-hidden="true" />
            {t(`kpi.${metric}`)}
          </span>
          <span className="flex items-center gap-2">
            <span className="w-4 border-t-2 border-dashed border-[#9a9c98]" aria-hidden="true" />
            {t("chart.previous")}
          </span>
        </div>
      )}
    </section>
  );
}
