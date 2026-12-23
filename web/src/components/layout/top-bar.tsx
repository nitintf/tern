import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

/** The bar above every dashboard page: page-specific content, then New link. */
export function TopBar({ children }: { children?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-15 items-stretch border-b">
      <div className="flex min-w-0 flex-1 items-stretch">{children}</div>
      <Link
        to="/links/new"
        className="label-caps flex w-[186px] items-center justify-center gap-2.5 border-l bg-coral text-ink hover:bg-[#d9482e]"
      >
        <Plus className="size-4" aria-hidden="true" />
        {t("actions.newLink")}
      </Link>
    </div>
  );
}

type Crumb = { label: ReactNode; to?: string };

/** Breadcrumbs for the top bar, such as Links / launch-day. */
export function Breadcrumbs({ items }: { items: Crumb[] }) {
  return (
    <nav aria-label="Breadcrumb" className="flex items-center gap-3 px-6 text-sm uppercase">
      {items.map((c, i) => (
        <span key={i} className="flex items-center gap-3">
          {i > 0 && <span className="text-[#8a8c8a]">/</span>}
          {c.to ? (
            <Link to={c.to} className="text-ink-muted hover:text-ink">
              {c.label}
            </Link>
          ) : (
            <span aria-current="page">{c.label}</span>
          )}
        </span>
      ))}
    </nav>
  );
}
