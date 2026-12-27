import { useSuspenseQuery } from "@tanstack/react-query";
import { Copy, ExternalLink, Power } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import { SectionHead } from "@/components/layout/section-head";
import { Breadcrumbs, TopBar } from "@/components/layout/top-bar";
import { Button } from "@/components/ui/button";
import { linkQueryOptions } from "../api/queries";
import type { Link } from "../api/types";
import { copyWithToast } from "../utils/copy";
import { countryName } from "../utils/countries";
import { displayShortUrl, formatDateTime, isBlocked } from "../utils/format";
import { DisableLinkDialog } from "./disable-link-dialog";
import { QrCard } from "./qr-card";
import { ShortLink } from "./short-link";
import { StatusBadge } from "./status-badge";

type Props = {
  code: string;
  /** Click stats for this link; the analytics feature fills this slot. */
  stats?: ReactNode;
};

function Details({ link }: { link: Link }) {
  const { t } = useTranslation("links");
  const rows: [string, string, boolean?][] = [
    [t("detail.code"), link.code, true],
    [t("detail.created"), formatDateTime(link.created_at)],
    [t("detail.expires"), link.expires_at ? formatDateTime(link.expires_at) : t("detail.never")],
    ...(link.disabled_at ? ([[t("detail.disabledAt"), formatDateTime(link.disabled_at)]] as [string, string][]) : []),
    [t("detail.redirect"), "302 Found", true],
  ];
  return (
    <section aria-label={t("detail.details")}>
      <SectionHead title={t("detail.details")} as="h3" />
      <dl>
        {rows.map(([k, v, mono]) => (
          <div key={k} className="flex justify-between gap-4 border-b px-6 py-3.5 text-sm">
            <dt className="text-ink-muted">{k}</dt>
            <dd className={mono ? "text-right font-mono" : "text-right"}>{v}</dd>
          </div>
        ))}
      </dl>
      <p className="px-6 py-4 text-[13px] text-ink-muted">{t("detail.immutable")}</p>
    </section>
  );
}

/** Where iOS, Android and some countries' visitors go instead. Nothing when the link has no targets. */
function Targeting({ link }: { link: Link }) {
  const { t } = useTranslation("links");
  const rows: [string, string][] = [
    ...(link.ios ? ([[t("targeting.ios"), link.ios]] as [string, string][]) : []),
    ...(link.android ? ([[t("targeting.android"), link.android]] as [string, string][]) : []),
    ...Object.entries(link.geo ?? {})
      .map(([cc, url]) => [countryName(cc), url] as [string, string])
      .sort((a, b) => a[0].localeCompare(b[0])),
  ];
  if (rows.length === 0) return null;
  return (
    <section aria-label={t("targeting.detailTitle")} className="border-b">
      <SectionHead title={t("targeting.detailTitle")} as="h3" />
      <dl>
        {rows.map(([k, v]) => (
          <div key={k} className="flex flex-col gap-1 border-b px-6 py-3 text-sm last:border-b-0">
            <dt className="text-ink-muted">{k}</dt>
            <dd className="truncate font-mono text-[13px]" title={v}>
              {v}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export function LinkDetailPage({ code, stats }: Props) {
  const { t } = useTranslation("links");
  const { data: link } = useSuspenseQuery(linkQueryOptions(code));
  const [confirmOpen, setConfirmOpen] = useState(false);
  const short = displayShortUrl(link.short_url);
  const qrName = `${short.replace(/[^\w-]+/g, "-")}-qr`;

  return (
    <>
      <TopBar>
        <Breadcrumbs
          items={[{ label: t("detail.breadcrumb"), to: "/links" }, { label: <span className="font-mono normal-case">{link.code}</span> }]}
        />
      </TopBar>
      <div className="page-scroll">

        <header className="pinstripe flex flex-wrap items-end gap-8 border-b px-8 pt-10 pb-8">
          <div className="min-w-0 flex-[1_1_420px]">
            <div className="mb-4.5 flex items-center gap-3">
              <StatusBadge link={link} />
              {link.custom && <span className="border px-2 py-0.5 text-xs uppercase text-ink-muted">{t("detail.customTag")}</span>}
            </div>
            <h1 className="mb-3.5 text-[40px] leading-12 tracking-[-1.2px] break-all">
              <ShortLink url={link.short_url} />
            </h1>
            {isBlocked(link) ? (
              <>
                {/* Not a link: one click away from a phishing or malware page is too close. */}
                <p className="truncate text-[15px] text-ink-muted line-through">{link.url}</p>
                <p className="mt-3 max-w-[60ch] text-sm text-destructive">
                  {t(`detail.blocked.${link.disabled_reason}`)} {t("detail.blockedHelp")}
                </p>
              </>
            ) : (
              <a
                href={link.url}
                target="_blank"
                rel="noreferrer noopener"
                className="inline-flex max-w-full items-center gap-2 text-[15px] text-ink-muted hover:text-ink"
              >
                <span className="truncate">{link.url}</span>
                <ExternalLink className="size-4 flex-none" aria-hidden="true" />
              </a>
            )}
          </div>
          <div className="flex [&>*+*]:border-l-0">
            <Button onClick={() => void copyWithToast(link.short_url, short, t)}>
              <Copy aria-hidden="true" />
              {t("detail.copy")}
            </Button>
            <Button
              variant="outline"
              className="text-destructive"
              disabled={link.status !== "active"}
              onClick={() => setConfirmOpen(true)}
            >
              <Power aria-hidden="true" />
              {link.status === "disabled" ? t("detail.disabled") : t("detail.disable")}
            </Button>
          </div>
        </header>

        <div className="grid flex-1 grid-cols-[minmax(0,1fr)_320px]">
          <div className="min-w-0">{stats}</div>
          <aside className="flex flex-col border-l">
            <section aria-label={t("detail.qr")} className="border-b">
              <SectionHead title={t("detail.qr")} as="h3" />
              <QrCard url={link.short_url} name={qrName} title={short} />
            </section>
            <Targeting link={link} />
            <Details link={link} />
          </aside>
        </div>

        <DisableLinkDialog link={link} open={confirmOpen} onOpenChange={setConfirmOpen} />
      </div>
    </>
  );
}

export function LinkNotFound() {
  const { t } = useTranslation("links");
  return (
    <>
      <TopBar>
        <Breadcrumbs items={[{ label: t("detail.breadcrumb"), to: "/links" }]} />
      </TopBar>
      <div className="page-scroll">
        <div className="pinstripe flex flex-col items-start gap-4 border-b px-8 py-16">
          <p className="kicker">{t("detail.notFoundTitle")}</p>
          <h1 className="text-[40px] leading-12 tracking-[-0.8px]">{t("detail.notFoundBody")}</h1>
        </div>
      </div>
    </>
  );
}
