import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Monitor, Smartphone } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { ErrorState } from "@/components/layout/error-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api-errors";
import { revokeSessionMutationOptions } from "../api/mutations";
import { sessionsQueryOptions } from "../api/queries";
import type { Session } from "../api/types";
import { describeDevice } from "../utils/device";
import { longDate, timeAgo } from "../utils/time";

/** Every signed-in device, this one first, each with Sign out. */
export function SessionsList() {
  const { t } = useTranslation("settings");
  const sessions = useQuery(sessionsQueryOptions());

  if (sessions.isPending) return <Skeleton className="h-36 w-full" />;
  if (sessions.isError)
    return (
      <div className="border">
        <ErrorState message={errorMessage(sessions.error, t, "settings")} onRetry={() => void sessions.refetch()} />
      </div>
    );

  const list = [...sessions.data].sort((a, b) => Number(b.current) - Number(a.current));
  return (
    <ul className="border" aria-label={t("sessions.listLabel")}>
      {list.map((s) => (
        <SessionRow key={s.id} session={s} />
      ))}
    </ul>
  );
}

function SessionRow({ session: s }: { session: Session }) {
  const { t } = useTranslation("settings");
  const qc = useQueryClient();
  const revoke = useMutation(revokeSessionMutationOptions(qc));
  const { browser, os } = describeDevice(s.user_agent);
  const device =
    browser && os
      ? t("sessions.device", { browser, os })
      : browser || os || t("sessions.unknownDevice");
  const mobile = os === "iOS" || os === "Android";
  const seen = s.current ? t("sessions.activeNow") : (timeAgo(s.last_seen_at) ?? t("sessions.activeNow"));
  const Icon = mobile ? Smartphone : Monitor;

  return (
    <li className="flex items-center gap-4 px-5 py-4 [&+&]:border-t">
      <Icon aria-hidden="true" className="size-5 flex-none text-ink-muted" />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-2">
          {device}
          {s.current && <span className="bg-coral px-2 py-0.5 text-[11px] uppercase text-ink">{t("sessions.thisDevice")}</span>}
        </span>
        <span className="text-[13px] text-ink-muted">
          {[s.ip, seen, t("sessions.since", { date: longDate.format(new Date(s.created_at)) })].filter(Boolean).join(" · ")}
        </span>
      </div>
      {!s.current && (
        <Button
          variant="outline"
          size="sm"
          disabled={revoke.isPending}
          aria-label={t("sessions.revokeLabel", { device })}
          onClick={() =>
            revoke.mutate(s.id, {
              onSuccess: () => toast.success(t("sessions.revoked", { device })),
              onError: (err) => toast.error(errorMessage(err, t, "settings")),
            })
          }
        >
          {t("sessions.revoke")}
        </Button>
      )}
    </li>
  );
}
