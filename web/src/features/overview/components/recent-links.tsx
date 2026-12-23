import { Link as RouterLink } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { SectionHead } from "@/components/layout/section-head";
import { formatDate, type Link, ShortLink, StatusBadge } from "@/features/links";

/** The newest few links, each opening its detail page. */
export function RecentLinks({ links }: { links: Link[] }) {
  const { t } = useTranslation("overview");
  return (
    <section aria-label={t("recent.title")} className="border-b">
      <SectionHead
        title={t("recent.title")}
        aside={
          <RouterLink to="/links" className="flex items-center gap-2 text-ink hover:underline">
            {t("recent.all")}
            <ArrowRight className="size-4" aria-hidden="true" />
          </RouterLink>
        }
      />
      <ul>
        {links.map((l) => (
          <li key={l.code} className="border-b last:border-b-0 hover:bg-mist">
            <RouterLink to="/links/$code" params={{ code: l.code }} className="flex items-center gap-4 px-6 py-3.5">
              <span className="min-w-0 flex-1">
                <ShortLink url={l.short_url} className="block truncate text-sm" />
                <span className="block truncate text-[13px] text-ink-muted">{l.url}</span>
              </span>
              <span className="text-[13px] whitespace-nowrap text-ink-muted">{formatDate(l.created_at)}</span>
              <StatusBadge status={l.status} />
            </RouterLink>
          </li>
        ))}
      </ul>
    </section>
  );
}
