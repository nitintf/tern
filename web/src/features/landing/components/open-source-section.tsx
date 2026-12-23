import { useTranslation } from "react-i18next";
import { SectionIntro } from "./section-intro";

export function OpenSourceSection() {
  const { t } = useTranslation("landing");
  const pillars = t("openSource.pillars", { returnObjects: true }) as { title: string; body: string }[];
  return (
    <section id="open" className="border-b">
      <SectionIntro kicker={t("openSource.kicker")} title={t("openSource.title")} body={t("openSource.body")} />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(280px,1fr))]">
        {pillars.map((p, i) => (
          <div key={p.title} className="flex flex-col gap-2.5 px-8 pt-7 pb-9 [&+&]:border-l">
            <span className="mb-[18px] flex size-10 items-center justify-center bg-graphite font-mono text-[13px] text-graphite-muted">
              {String(i + 1).padStart(2, "0")}
            </span>
            <h3 className="text-[22px] leading-[30.8px] tracking-[-0.88px]">{p.title}</h3>
            <p className="max-w-[420px] leading-[20.8px] text-ink-muted">{p.body}</p>
          </div>
        ))}
      </div>
    </section>
  );
}
