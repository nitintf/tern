import { useTranslation } from "react-i18next";

/** Shown in place of charts while the server doesn't record clicks. */
export function StatsUnavailable() {
  const { t } = useTranslation("analytics");
  return (
    <div className="pinstripe flex flex-col items-start gap-3 border-b px-8 py-12">
      <p className="kicker">{t("unavailable.kicker")}</p>
      <h2 className="text-[26px] leading-[33.8px] tracking-[-0.52px]">{t("unavailable.title")}</h2>
      <p className="max-w-[560px] text-ink-muted">{t("unavailable.body")}</p>
    </div>
  );
}
