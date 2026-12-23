import { Link as RouterLink } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import type { Link } from "../api/types";
import { formatDate, hostOf, statusNote } from "../utils/format";
import { LinkRowActions } from "./link-row-actions";
import { ShortLink } from "./short-link";
import { StatusBadge } from "./status-badge";

export function LinksTable({ links }: { links: Link[] }) {
  const { t } = useTranslation("links");
  return (
    <Table className="text-[15px]">
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="pl-8">{t("table.shortLink")}</TableHead>
          <TableHead>{t("table.destination")}</TableHead>
          <TableHead>{t("table.status")}</TableHead>
          <TableHead>{t("table.created")}</TableHead>
          <TableHead className="pr-6 text-right">{t("table.actions")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {links.map((l) => {
          const live = l.status === "active";
          return (
            <TableRow key={l.code}>
              <TableCell className="py-[18px] pl-8 whitespace-nowrap">
                <RouterLink to="/links/$code" params={{ code: l.code }} className="text-sm hover:underline">
                  <ShortLink url={l.short_url} muted={!live} />
                </RouterLink>
                {l.custom && (
                  <span className="ml-2 border px-1.5 py-px text-[11px] uppercase text-ink-muted">{t("table.alias")}</span>
                )}
              </TableCell>
              <TableCell className="max-w-[320px]">
                <span className={cn("block truncate", !live && "text-ink-muted")}>{hostOf(l.url)}</span>
                <span className="block truncate text-[13px] text-ink-muted">{l.url}</span>
              </TableCell>
              <TableCell className="whitespace-nowrap">
                <StatusBadge status={l.status} />
                <span className="mt-1 block text-xs text-ink-muted">{statusNote(l, t)}</span>
              </TableCell>
              <TableCell className="text-sm whitespace-nowrap text-ink-muted">{formatDate(l.created_at)}</TableCell>
              <TableCell className="pr-4">
                <LinkRowActions link={l} />
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

export function LinksTableSkeleton({ rows = 6 }: { rows?: number }) {
  const { t } = useTranslation("links");
  return (
    <div className="flex flex-col" aria-busy="true" aria-label={t("table.loading")}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center gap-8 border-b px-8 py-5">
          <Skeleton className="h-4 w-40" />
          <Skeleton className="h-4 flex-1" />
          <Skeleton className="h-5 w-20" />
          <Skeleton className="h-4 w-24" />
        </div>
      ))}
    </div>
  );
}
