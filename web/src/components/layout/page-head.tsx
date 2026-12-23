import type { ReactNode } from "react";

type PageHeadProps = {
  kicker: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  /** Shown on the right, such as stats or a range picker. */
  aside?: ReactNode;
  titleClassName?: string;
};

/** The pinstriped heading block at the top of each dashboard page. */
export function PageHead({ kicker, title, description, aside, titleClassName }: PageHeadProps) {
  return (
    <header className="pinstripe flex flex-wrap items-end gap-8 border-b px-8 pt-12 pb-8">
      <div className="min-w-80 flex-1">
        <div className="kicker mb-5">{kicker}</div>
        <h1 className={titleClassName ?? "mb-2.5 text-[40px] leading-12 tracking-[-0.8px]"}>{title}</h1>
        {description && <div className="text-ink-muted">{description}</div>}
      </div>
      {aside}
    </header>
  );
}
