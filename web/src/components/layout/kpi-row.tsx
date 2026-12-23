import type { ReactNode } from "react";

export type Kpi = { label: ReactNode; value: ReactNode; note?: ReactNode };

/** A row of big numbers under the page head. */
export function KpiRow({ items }: { items: Kpi[] }) {
  return (
    <dl className="grid border-b" style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}>
      {items.map((k, i) => (
        <div key={i} className="flex flex-col gap-1.5 px-8 py-6 [&+&]:border-l">
          <dt className="text-xs uppercase text-ink-muted">{k.label}</dt>
          <dd className="text-[40px] leading-12 font-light tracking-[-1.2px]">{k.value}</dd>
          {k.note && <dd className="text-[13px] text-ink-muted">{k.note}</dd>}
        </div>
      ))}
    </dl>
  );
}
