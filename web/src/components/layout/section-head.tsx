import type { ReactNode } from "react";

/** The pinstriped title row at the top of a panel. */
export function SectionHead({ title, aside, as: Tag = "h2" }: { title: ReactNode; aside?: ReactNode; as?: "h2" | "h3" }) {
  return (
    <div className="pinstripe flex h-13 items-center justify-between gap-4 border-b px-6">
      <Tag className="text-sm uppercase">{title}</Tag>
      {aside && <span className="text-xs uppercase text-ink-muted">{aside}</span>}
    </div>
  );
}
