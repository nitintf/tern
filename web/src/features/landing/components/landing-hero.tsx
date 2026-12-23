import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { FlowDiagram } from "./flow-diagram";

export function LandingHero() {
  const { t } = useTranslation("landing");
  return (
    <section id="top" className="pinstripe border-b bg-stone">
      <div className="flex flex-wrap gap-8 px-[33px] py-8">
        <div className="flex min-h-[600px] min-w-0 flex-[0_1_520px] flex-col bg-graphite px-8 pt-8 pb-10 text-white">
          <p className="label-caps mb-6 text-graphite-muted">{t("hero.kicker")}</p>
          <h1 className="mb-8 text-[51px] leading-[61.2px] tracking-[-1.02px]">{t("hero.title")}</h1>
          <hr className="mt-auto mb-8 border-graphite-hairline" />
          <p className="mb-10 text-[19px] leading-[26.6px] text-graphite-muted">{t("hero.body")}</p>
          <div className="label-caps flex flex-wrap">
            <Link to="/signup" className="flex h-[54px] flex-[1_1_200px] items-center justify-center bg-coral text-ink hover:bg-[#d9482e]">
              {t("hero.cloud")}
            </Link>
            <a href="#deploy" className="flex h-[54px] flex-[1_1_200px] items-center justify-center border border-[#808080] hover:border-canvas">
              {t("hero.selfHost")}
            </a>
          </div>
        </div>
        <div className="flex min-w-0 flex-[1_1_520px] flex-col justify-center">
          <FlowDiagram />
        </div>
      </div>
    </section>
  );
}
