import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";

// Node rows as a share of the diagram's height; the curves below meet
// them at these heights in the 800 x 560 viewBox.
const ROWS = ["10.7%", "31.4%", "52.1%", "73.6%"];
// The highlighted path: a visitor's click going out as a 302.
const ACTIVE = 1;

const node = "absolute flex h-[8.6%] w-[18.75%] items-center justify-center border text-xs whitespace-nowrap uppercase";

/** What goes into Tern and what comes out, with one highlighted path. */
export function FlowDiagram() {
  const { t } = useTranslation("landing");
  const inputs = t("hero.inputs", { returnObjects: true }) as string[];
  const outputs = t("hero.outputs", { returnObjects: true }) as string[];
  const services = t("hero.services", { returnObjects: true }) as string[];

  return (
    <figure className="mx-auto flex w-[96%] max-w-[830px] flex-col gap-4">
      <figcaption className="sr-only">{t("hero.diagram")}</figcaption>
      <div aria-hidden="true" className="flex justify-between text-xs text-ink-muted uppercase">
        <span>{t("hero.flowIn")}</span>
        <span>{t("hero.flowOut")}</span>
      </div>
      <div aria-hidden="true" className="relative aspect-[800/560]">
        <svg viewBox="0 0 800 560" preserveAspectRatio="none" className="absolute inset-0 size-full overflow-visible">
          <g fill="none" stroke="#0d110f57" strokeWidth="1.25">
            {[
              "M150 80 C250 80 240 250 330 250",
              "M150 320 C250 320 240 290 330 290",
              "M150 440 C250 440 240 310 330 310",
              "M470 250 C560 250 550 80 650 80",
              "M470 290 C560 290 550 320 650 320",
              "M470 310 C560 310 550 440 650 440",
            ].map((d) => (
              <path key={d} d={d} vectorEffect="non-scaling-stroke" />
            ))}
          </g>
          <g fill="none" stroke="#0d110f" strokeWidth="1.75">
            <path d="M150 200 C250 200 240 270 330 270" vectorEffect="non-scaling-stroke" />
            <path d="M470 270 C560 270 550 200 650 200" vectorEffect="non-scaling-stroke" />
          </g>
        </svg>
        {inputs.map((label, i) => (
          <div
            key={label}
            style={{ top: ROWS[i] }}
            className={cn(node, "left-0", i === ACTIVE ? "border-ink bg-white" : "border-hairline bg-canvas")}
          >
            {label}
          </div>
        ))}
        {outputs.map((label, i) => (
          <div
            key={label}
            style={{ top: ROWS[i] }}
            className={cn(node, "right-0", i === ACTIVE ? "border-ink bg-ink text-white" : "border-hairline bg-canvas")}
          >
            {label}
          </div>
        ))}
        <div className="absolute top-[37.5%] left-[41.25%] flex h-1/4 w-[17.5%] flex-col items-center justify-center gap-2.5 bg-ink text-white outline outline-offset-8 outline-[#0d110f38]">
          <svg viewBox="0 0 128 128" className="size-[38%]" fill="#e8553a">
            <path d="M16 30 L64 44 L112 30 L100 50 L64 60 L28 50 Z" />
            <path d="M55 56 H73 V106 L64 95 L55 106 Z" />
          </svg>
          <span className="text-xs tracking-[0.06em] uppercase">{t("hero.core")}</span>
        </div>
        <div className="absolute top-[70%] left-[33.75%] grid h-[7%] w-[32.5%] grid-cols-3">
          {services.map((s, i) => (
            <span
              key={s}
              className={cn(
                "flex items-center justify-center border border-hairline text-[11px] uppercase",
                i > 0 && "border-l-0",
                i === 0 ? "bg-coral" : "bg-canvas",
              )}
            >
              {s}
            </span>
          ))}
        </div>
      </div>
    </figure>
  );
}
