import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import type { Link } from "../api/types";
import { isBlocked } from "../utils/format";

const look: Record<Link["status"] | "blocked", { box: string; dot: string }> = {
  active: { box: "border-ink bg-ink text-white", dot: "bg-coral" },
  expired: { box: "border-stone bg-stone text-ink-muted", dot: "bg-[#8a8c8a]" },
  disabled: { box: "border-hairline text-ink-muted", dot: "bg-transparent" },
  blocked: { box: "border-destructive text-destructive", dot: "bg-destructive" },
};

/** The link's status; a link Tern blocked shows as Blocked, not Disabled. */
export function StatusBadge({ link }: { link: Pick<Link, "status" | "disabled_reason"> }) {
  const { t } = useTranslation("links");
  const shown = isBlocked(link) ? "blocked" : link.status;
  return (
    <span className={cn("inline-flex items-center gap-2 border px-2 py-0.5 text-xs uppercase", look[shown].box)}>
      <span className={cn("size-[7px]", look[shown].dot)} aria-hidden="true" />
      {t(`status.${shown}`)}
    </span>
  );
}
