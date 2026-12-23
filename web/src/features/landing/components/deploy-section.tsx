import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { REPO_URL } from "@/lib/config";
import { SectionIntro } from "./section-intro";

export function DeploySection() {
  const { t } = useTranslation("landing");
  return (
    <section id="deploy" className="scroll-mt-0 border-b">
      <SectionIntro kicker={t("deploy.kicker")} title={t("deploy.title")} body={t("deploy.body")} />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(360px,1fr))]">
        <div className="flex min-h-80 flex-col gap-5 bg-graphite p-8 text-white">
          <Heading title={t("deploy.cloud.title")} tag={t("deploy.cloud.tag")} tagClass="bg-coral text-ink" />
          <p className="max-w-[520px] leading-[20.8px] text-graphite-muted">{t("deploy.cloud.body")}</p>
          <p className="border-t border-graphite-hairline pt-5 text-sm leading-[22px] uppercase">{t("deploy.cloud.points")}</p>
          <Link to="/signup" className="label-caps mt-auto flex h-[54px] items-center self-start bg-coral px-8 text-ink hover:bg-[#d9482e]">
            {t("deploy.cloud.cta")}
          </Link>
        </div>
        <div className="flex min-h-80 flex-col gap-5 border-l p-8">
          <Heading title={t("deploy.selfHosted.title")} tag={t("deploy.selfHosted.tag")} tagClass="bg-stone text-ink-muted" />
          <p className="max-w-[520px] leading-[20.8px] text-ink-muted">{t("deploy.selfHosted.body")}</p>
          <p className="border-t pt-5 text-sm leading-[22px] uppercase">{t("deploy.selfHosted.points")}</p>
          <a href={REPO_URL} className="label-caps mt-auto flex h-[54px] items-center self-start border px-8 hover:bg-stone">
            {t("deploy.selfHosted.cta")}
          </a>
        </div>
      </div>
    </section>
  );
}

function Heading({ title, tag, tagClass }: { title: string; tag: string; tagClass: string }) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <h3 className="mr-2 text-[26px] leading-[33.8px] tracking-[-0.52px]">{title}</h3>
      <span className={`px-2 py-0.5 text-xs leading-[18px] uppercase ${tagClass}`}>{tag}</span>
    </div>
  );
}
