import { useTranslation } from "react-i18next";

/** The graphite card on the left of the sign-in and sign-up pages. */
export function AuthPanel() {
  const { t } = useTranslation("auth");
  const facts = t("panel.facts", { returnObjects: true }) as string[];

  return (
    <section className="pinstripe flex min-h-0 min-w-0 flex-[1_1_520px] border-r bg-stone p-6 max-lg:hidden">
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden bg-graphite p-7 text-white">
        <p className="label-caps mb-4 text-graphite-muted">{t("panel.kicker")}</p>
        <h2 className="max-w-[480px] text-[38px] leading-[46px] tracking-[-0.76px] whitespace-pre-line">
          {t("panel.title")}
        </h2>

        <div className="my-7 min-w-0 border border-graphite-hairline" aria-hidden="true">
          <div className="flex justify-between border-b border-graphite-hairline bg-graphite-raised px-5 py-3.5 font-mono text-xs uppercase text-graphite-muted">
            <span>{t("panel.previewLabel")}</span>
            <span className="text-coral">{t("panel.previewState")}</span>
          </div>
          <div className="flex flex-col gap-4 p-5 font-mono text-[13px] leading-[21px]">
            <span className="truncate text-[#8f989b]">
              https://example.com/blog/2026/12/how-we-moved-our-stack?utm_source=newsletter
            </span>
            <div className="flex items-center justify-between gap-3 bg-ink px-4 py-3.5">
              <span className="text-base">
                tern.li/<span className="text-coral">ejQ3f0S</span>
              </span>
              <span className="bg-coral px-2 py-0.5 text-[11px] uppercase text-ink">{t("panel.active")}</span>
            </div>
          </div>
        </div>

        <p className="max-w-[440px] text-base leading-normal text-graphite-muted">{t("panel.body")}</p>
        <hr className="mt-auto mb-6 border-graphite-hairline" />
        <div className="grid grid-cols-3 border border-graphite-hairline">
          {facts.map((text, i) => (
            <div key={text} className="flex flex-col gap-1.5 px-5 py-4 [&+&]:border-l [&+&]:border-graphite-hairline">
              <span className="font-mono text-xs text-coral">{String(i + 1).padStart(2, "0")}</span>
              <span className="text-sm leading-[19px] text-[#d9dee0]">{text}</span>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
