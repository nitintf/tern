import { useTranslation } from "react-i18next";
import { SHORT_DOMAIN } from "@/lib/config";
import { hostOf } from "../utils/format";
import { LinkQr } from "./link-qr";

type Props = {
  /** The alias, or null while Tern will pick a random code. */
  code: string | null;
  url: string;
  expires: Date | null;
};

const expiryFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });

/** The graphite card that shows the link as it will be, while you type. */
export function LinkPreviewCard({ code, url, expires }: Props) {
  const { t } = useTranslation("links");
  const shown = code || "•••••••";
  return (
    <div className="flex flex-col bg-graphite text-white">
      <div className="flex justify-between border-b border-graphite-hairline bg-graphite-raised px-5 py-3.5 font-mono text-xs uppercase text-graphite-muted">
        <span>{t("create.preview")}</span>
        <span className="text-coral">{t("create.previewReady")}</span>
      </div>
      <div className="flex flex-col gap-5 px-6 py-7">
        <span className="text-xs uppercase text-graphite-muted">{t("create.previewLabel")}</span>
        <span className="font-mono text-[28px] leading-[1.2] tracking-[-0.6px] break-all">
          {SHORT_DOMAIN}/<span className="text-coral">{shown}</span>
        </span>
        {url && <span className="truncate text-sm text-[#8f989b]">{t("create.previewGoesTo", { host: hostOf(url) })}</span>}
        <div className="flex items-center gap-5 border-t border-graphite-hairline pt-5">
          <div className="flex-none bg-white p-2.5">
            <LinkQr url={`https://${SHORT_DOMAIN}/${code ?? "preview"}`} size={100} />
          </div>
          <dl className="flex flex-col gap-3 text-sm">
            <div>
              <dt className="text-xs uppercase text-graphite-muted">{t("create.previewExpires")}</dt>
              <dd className="mt-0.5">{expires ? expiryFormat.format(expires) : t("create.previewNever")}</dd>
            </div>
            <div>
              <dt className="text-xs uppercase text-graphite-muted">{t("create.previewRedirect")}</dt>
              <dd className="mt-0.5 font-mono">302 Found</dd>
            </div>
          </dl>
        </div>
      </div>
    </div>
  );
}
