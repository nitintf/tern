import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

const WING = "M16 30 L64 44 L112 30 L100 50 L64 60 L28 50 Z";
const TAIL = "M55 56 H73 V106 L64 95 L55 106 Z";

/** The coral call to action at the bottom of the page. */
export function StartSection() {
  const { t } = useTranslation("landing");
  return (
    <section className="flex min-h-[440px] flex-wrap bg-coral text-black">
      <div className="flex flex-[1_1_480px] flex-col px-8 pt-12 pb-8">
        <p className="kicker mb-7 before:!bg-ink">{t("start.kicker")}</p>
        <h2 className="mb-5 max-w-[560px] text-[51px] leading-[61.2px] tracking-[-1.02px]">{t("start.title")}</h2>
        <p className="mb-10 max-w-[520px] text-[19px] leading-[26.6px]">{t("start.body")}</p>
        <hr className="mt-auto mb-6 border-[#00000026]" />
        <div className="label-caps flex flex-wrap">
          <Link to="/signup" className="flex h-15 items-center bg-graphite px-10 text-white hover:bg-[#2b3133]">
            {t("start.cloud")}
          </Link>
          <a href="#deploy" className="flex h-15 items-center border border-[#00000040] px-10">
            {t("start.selfHost")}
          </a>
        </div>
      </div>
      <div
        aria-hidden="true"
        className="relative min-h-70 flex-[1_1_400px] overflow-hidden border-l border-[#00000026] bg-[repeating-linear-gradient(90deg,#0000000f_0,#0000000f_1px,transparent_0,transparent_3px)]"
      >
        <svg viewBox="0 0 128 128" className="absolute -right-10 -bottom-[70px] size-[520px]">
          <g fill="none" stroke="#0d110f" strokeWidth="0.6">
            <path d={WING} />
            <path d={TAIL} />
          </g>
        </svg>
        <svg viewBox="0 0 128 128" className="absolute top-12 right-15 size-55">
          <g fill="#0d110f">
            <path d={WING} />
            <path d={TAIL} />
          </g>
        </svg>
      </div>
    </section>
  );
}
