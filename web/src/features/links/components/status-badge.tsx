import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import type { LinkStatus } from "../api/types";

const look: Record<LinkStatus, { box: string; dot: string }> = {
  active: { box: "border-ink bg-ink text-white", dot: "bg-coral" },
  expired: { box: "border-stone bg-stone text-ink-muted", dot: "bg-[#8a8c8a]" },
  disabled: { box: "border-hairline text-ink-muted", dot: "bg-transparent" },
};

export function StatusBadge({ status }: { status: LinkStatus }) {
  const { t } = useTranslation("links");
  return (
    <span className={cn("inline-flex items-center gap-2 border px-2 py-0.5 text-xs uppercase", look[status].box)}>
      <span className={cn("size-[7px]", look[status].dot)} aria-hidden="true" />
      {t(`status.${status}`)}
    </span>
  );
}
