import { useTranslation } from "react-i18next";
import { SectionHead } from "@/components/layout/section-head";
import type { Bucket } from "../api/types";
import { shares } from "../utils/chart";

const num = new Intl.NumberFormat();

/** A titled list of buckets with a bar for each, like top referrers. */
export function BreakdownList({ title, buckets }: { title: string; buckets: Bucket[] }) {
  const { t } = useTranslation("analytics");
  const s = shares(buckets.map((b) => b.clicks));
  return (
    <section aria-label={title} className="min-w-0 [&+&]:border-l">
      <SectionHead title={title} aside={t("breakdown.clicks")} as="h3" />
      {buckets.length === 0 ? (
        <p className="px-6 py-5 text-sm text-ink-muted">{t("breakdown.empty")}</p>
      ) : (
        <ul className="py-2">
          {buckets.map((b, i) => (
            <li key={b.name} className="flex flex-col gap-1.5 px-6 py-2.5">
              <span className="flex justify-between gap-3 text-sm">
                <span className="truncate">{b.name}</span>
                <span className="font-mono whitespace-nowrap">
                  {num.format(b.clicks)} <span className="text-ink-muted">{s[i]!.percent}%</span>
                </span>
              </span>
              <span className="block h-1.5 bg-mist" aria-hidden="true">
                <span className="block h-full bg-coral" style={{ width: `${s[i]!.width}%` }} />
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
