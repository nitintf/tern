import { ArrowRight } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { SectionIntro } from "./section-intro";

type Feature = { title: string; body: string; file: string; lang: string; code: string };

/** Features on the left; the picked one is shown in the panel on the right. */
export function ProductSection() {
  const { t } = useTranslation("landing");
  const features = t("product.features", { returnObjects: true }) as Feature[];
  const [active, setActive] = useState(0);
  const shown = features[active]!;

  return (
    <section id="product" className="border-b">
      <SectionIntro kicker={t("product.kicker")} title={t("product.title")} body={t("product.body")} />
      <div className="flex flex-wrap">
        <div className="flex min-w-0 flex-[1_1_420px] flex-col">
          {features.map((f, i) => {
            const on = i === active;
            return (
              <button
                key={f.title}
                type="button"
                aria-pressed={on}
                onClick={() => setActive(i)}
                className={cn(
                  "flex w-full flex-1 items-start gap-6 border-b px-8 py-7 text-left normal-case",
                  on ? "bg-graphite text-white" : "hover:bg-stone",
                )}
              >
                <span className={cn("w-7 flex-none pt-[5px] font-mono text-[13px]", on ? "text-graphite-muted" : "text-ink-muted")}>
                  {String(i + 1).padStart(2, "0")}
                </span>
                <span className="flex min-w-0 flex-1 flex-col gap-2">
                  <span className="text-[22px] leading-[30.8px] tracking-[-0.88px]">{f.title}</span>
                  <span className={cn("max-w-[440px] leading-[20.8px]", on ? "text-graphite-muted" : "text-ink-muted")}>
                    {f.body}
                  </span>
                </span>
                <ArrowRight aria-hidden="true" className={cn("mt-1.5 size-5 flex-none text-coral", !on && "opacity-0")} />
              </button>
            );
          })}
        </div>
        <div className="flex min-h-[560px] min-w-0 flex-[1_1_520px] flex-col bg-graphite text-white" aria-live="polite">
          <div className="flex justify-between border-b border-graphite-hairline bg-graphite-raised px-5 py-3.5 font-mono text-xs leading-4 text-graphite-muted uppercase">
            <span>{shown.file}</span>
            <span>{shown.lang}</span>
          </div>
          <pre className="flex-1 overflow-auto px-6 py-7 font-mono text-[13px] leading-[21px] text-[#d9dee0]">{shown.code}</pre>
        </div>
      </div>
    </section>
  );
}
