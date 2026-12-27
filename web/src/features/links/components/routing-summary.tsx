import { Apple, ArrowRight, Smartphone, Users } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { flag } from "@/features/analytics";
import { countryName } from "../utils/countries";
import { hostOf } from "../utils/format";
import { isHttpUrl } from "../utils/schemas";

type Props = { url: string; ios: string; android: string; geo: { country: string; url: string }[] };

/** Who goes where, in the order the redirect checks: devices, then countries, then everyone else. */
export function RoutingSummary({ url, ios, android, geo }: Props) {
  const { t } = useTranslation("links");
  const rows: { who: ReactNode; icon: ReactNode; to: string }[] = [];
  if (ios && isHttpUrl(ios)) rows.push({ who: t("create.routingIos"), icon: <Apple className="size-4" aria-hidden="true" />, to: ios });
  if (android && isHttpUrl(android))
    rows.push({ who: t("create.routingAndroid"), icon: <Smartphone className="size-4" aria-hidden="true" />, to: android });
  for (const g of geo) {
    if (g.country && isHttpUrl(g.url))
      rows.push({ who: countryName(g.country), icon: <span aria-hidden="true">{flag(g.country)}</span>, to: g.url });
  }
  const everyone = isHttpUrl(url) ? url : "";

  return (
    <section aria-label={t("create.routing")} className="panel">
      <h2 className="border-b px-5 py-3.5 text-xs uppercase">{t("create.routing")}</h2>
      {!everyone && rows.length === 0 ? (
        <p className="px-5 py-5 text-sm text-ink-muted">{t("create.routingEmpty")}</p>
      ) : (
        <ul className="divide-y">
          {[...rows, ...(everyone ? [{ who: t("create.routingEveryone"), icon: <Users className="size-4" aria-hidden="true" />, to: everyone }] : [])].map(
            (r, i) => (
              <li key={i} className="flex items-center gap-3 px-5 py-3 text-sm">
                <span className="flex w-5 flex-none justify-center text-ink-muted">{r.icon}</span>
                <span className="w-[110px] flex-none truncate">{r.who}</span>
                <ArrowRight className="size-3.5 flex-none text-ink-muted" aria-hidden="true" />
                <span className="min-w-0 truncate font-mono text-[13px] text-ink-muted" title={r.to}>
                  {hostOf(r.to)}
                </span>
              </li>
            ),
          )}
        </ul>
      )}
    </section>
  );
}
