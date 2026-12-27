import { Download } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { downloadQr } from "../utils/qr-download";
import { LinkQr, QR_COLORS } from "./link-qr";

/** The link's QR code, with a color and the Tern mark to choose, and PNG and SVG downloads of what is shown. */
export function QrCard({ url, name, title }: { url: string; name: string; title: string }) {
  const { t } = useTranslation("links");
  const ref = useRef<SVGSVGElement>(null);
  const [logo, setLogo] = useState(true);
  const [color, setColor] = useState<string>(QR_COLORS[0]);
  return (
    <div className="flex flex-col gap-5 p-6">
      <div className="mx-auto border bg-white p-4">
        <LinkQr ref={ref} url={url} title={title} logo={logo} color={color} size={200} />
      </div>
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor="qr-logo" className="text-[13px] normal-case">
          {t("qr.logo")}
        </Label>
        <Switch id="qr-logo" checked={logo} onCheckedChange={setLogo} />
      </div>
      <div className="flex items-center justify-between gap-3">
        <span className="text-[13px]" id="qr-color">
          {t("qr.color")}
        </span>
        <ToggleGroup type="single" value={color} onValueChange={(v) => v && setColor(v)} aria-labelledby="qr-color" className="gap-1.5">
          {QR_COLORS.map((c) => (
            <ToggleGroupItem
              key={c}
              value={c}
              aria-label={t(`qr.colors.${c.slice(1)}`)}
              title={t(`qr.colors.${c.slice(1)}`)}
              className="size-8! min-w-8! border-2! border-transparent! bg-transparent! p-0! data-[state=on]:border-ink!"
            >
              <span className="block size-5" style={{ background: c }} aria-hidden="true" />
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      </div>
      <div className="grid grid-cols-2">
        {(["png", "svg"] as const).map((format) => (
          <Button
            key={format}
            variant="outline"
            size="sm"
            className="[&+&]:border-l-0"
            onClick={() => ref.current && void downloadQr(ref.current, name, format)}
          >
            <Download aria-hidden="true" />
            {t(format === "png" ? "detail.downloadPng" : "detail.downloadSvg")}
          </Button>
        ))}
      </div>
    </div>
  );
}
