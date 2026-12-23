import { useState } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import type { ClickStats } from "../api/types";
import { niceMax } from "../utils/chart";

const dayFormat = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" });
const axisFormat = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone: "UTC" });
const num = new Intl.NumberFormat();

/**
 * Clicks per day as bars: one series, one hue. Each bar's hit area is the
 * full column height, and the same data is one click away as a table.
 */
export function ClickChart({ daily }: { daily: ClickStats["daily"] }) {
  const { t } = useTranslation("analytics");
  const [view, setView] = useState<"chart" | "table">("chart");
  const max = niceMax(Math.max(...daily.map((d) => d.clicks), 0));
  const n = daily.length;
  const labelEvery = n <= 7 ? 1 : n <= 31 ? 7 : 15;
  const ticks = [max, max / 2, 0];

  return (
    <div>
      <div className="flex justify-end px-2 pt-2">
        <div role="group" aria-label={t("common:chart.sampleView")} className="flex text-[13px] uppercase">
          {(["chart", "table"] as const).map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={view === v}
              onClick={() => setView(v)}
              className={cn("h-10 border px-4 uppercase [&+&]:border-l-0", view === v ? "bg-graphite text-white" : "hover:bg-stone")}
            >
              {t(`common:chart.${v}`)}
            </button>
          ))}
        </div>
      </div>

      {view === "chart" ? (
        <div className="grid grid-cols-[56px_1fr] px-8 pt-4 pb-5 pl-4">
          <div className="relative h-64" aria-hidden="true">
            {ticks.map((v, i) => (
              <span key={i} className="absolute right-3 -translate-y-1/2 font-mono text-[11px] text-ink-muted" style={{ top: `${(i / 2) * 100}%` }}>
                {num.format(v)}
              </span>
            ))}
          </div>
          <div className="relative h-64">
            {ticks.map((_, i) => (
              <span key={i} className="absolute inset-x-0 border-t border-stone" style={{ top: `${(i / 2) * 100}%` }} aria-hidden="true" />
            ))}
            <ol className="absolute inset-0 flex items-stretch gap-0.5 border-b border-ink">
              {daily.map((d, i) => {
                const h = (d.clicks / max) * 100;
                const pos = i / Math.max(n - 1, 1);
                const date = dayFormat.format(new Date(d.date));
                return (
                  <li
                    key={d.date}
                    tabIndex={0}
                    aria-label={t("chart.bar", { date, count: d.clicks })}
                    className="group relative flex min-w-0 flex-1 items-end outline-none"
                  >
                    <span className="absolute inset-0 hidden bg-ink/5 group-hover:block group-focus-visible:block" aria-hidden="true" />
                    <span className="relative block w-full rounded-t-[3px] bg-coral group-hover:opacity-80" style={{ height: `${h}%` }} />
                    <span
                      className="pointer-events-none absolute z-10 hidden bg-graphite px-3 py-2 whitespace-nowrap text-white group-hover:block group-focus-visible:block"
                      style={{
                        bottom: `calc(${h}% + 10px)`,
                        left: "50%",
                        transform: `translateX(${pos < 0.12 ? "-12%" : pos > 0.88 ? "-88%" : "-50%"})`,
                      }}
                      aria-hidden="true"
                    >
                      <span className="block text-xs uppercase text-graphite-muted">{date}</span>
                      <span className="block font-mono text-sm">{t("chart.clicks", { count: d.clicks })}</span>
                    </span>
                  </li>
                );
              })}
            </ol>
          </div>
          <span />
          <div className="flex gap-0.5 pt-2.5" aria-hidden="true">
            {daily.map((d, i) => (
              <span key={d.date} className="relative h-3.5 min-w-0 flex-1">
                {(n - 1 - i) % labelEvery === 0 && (
                  <span className="absolute left-1/2 -translate-x-1/2 font-mono text-[11px] whitespace-nowrap text-ink-muted">
                    {axisFormat.format(new Date(d.date))}
                  </span>
                )}
              </span>
            ))}
          </div>
        </div>
      ) : (
        <div className="max-h-[340px] overflow-y-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs uppercase text-ink-muted">
                <th scope="col" className="border-b px-8 py-3 font-normal">{t("common:chart.day")}</th>
                <th scope="col" className="border-b px-8 py-3 text-right font-normal">{t("kpi.clicks")}</th>
              </tr>
            </thead>
            <tbody>
              {[...daily].reverse().map((d) => (
                <tr key={d.date} className="hover:bg-mist">
                  <td className="border-b px-8 py-2.5">{dayFormat.format(new Date(d.date))}</td>
                  <td className="border-b px-8 py-2.5 text-right font-mono">{num.format(d.clicks)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
