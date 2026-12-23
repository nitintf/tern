import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Mail } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { GitHubIcon, GoogleIcon } from "@/components/brand/provider-icons";
import { ErrorState } from "@/components/layout/error-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrentUser } from "@/features/auth";
import { errorMessage } from "@/lib/api-errors";
import { connectUrl } from "../api/account.api";
import { disconnectMutationOptions } from "../api/mutations";
import { connectionsQueryOptions } from "../api/queries";
import type { Connection } from "../api/types";
import { longDate } from "../utils/time";

const ICONS: Record<string, ReactNode> = {
  google: <GoogleIcon className="size-5" />,
  github: <GitHubIcon className="size-5" />,
};

/** Email (always on), then each provider with Connect or Disconnect. */
export function SignInMethods() {
  const { t } = useTranslation("settings");
  const user = useCurrentUser();
  const connections = useQuery(connectionsQueryOptions());

  return (
    <div className="border">
      <Row
        icon={<Mail aria-hidden="true" className="size-5 text-ink-muted" />}
        label={t("signIn.email")}
        body={t("signIn.emailBody", { email: user.email })}
      />
      {connections.isPending &&
        [0, 1].map((i) => (
          <div key={i} className="border-t px-5 py-4">
            <Skeleton className="h-10 w-full" />
          </div>
        ))}
      {connections.isError && (
        <div className="border-t">
          <ErrorState message={errorMessage(connections.error, t, "settings")} onRetry={() => void connections.refetch()} />
        </div>
      )}
      {connections.data?.map((c) => <ProviderRow key={c.provider} connection={c} />)}
      {connections.data?.length === 0 && <p className="border-t px-5 py-4 text-sm text-ink-muted">{t("signIn.noProviders")}</p>}
    </div>
  );
}

function ProviderRow({ connection: c }: { connection: Connection }) {
  const { t } = useTranslation("settings");
  const qc = useQueryClient();
  const disconnect = useMutation(disconnectMutationOptions(qc));
  const name = t(`signIn.providers.${c.provider}`, { defaultValue: c.provider });

  const body = c.connected_at
    ? t(c.enabled ? "signIn.connectedSince" : "signIn.connectedDisabled", { date: longDate.format(new Date(c.connected_at)) })
    : t("signIn.notConnected", { provider: name });

  const action = c.connected_at ? (
    <Button
      variant="outline"
      size="sm"
      disabled={disconnect.isPending}
      onClick={() =>
        disconnect.mutate(c.provider, {
          onSuccess: () => toast.success(t("signIn.disconnected", { provider: name })),
          onError: (err) => toast.error(errorMessage(err, t, "settings")),
        })
      }
    >
      {t("signIn.disconnect")}
    </Button>
  ) : (
    c.enabled && (
      <Button asChild variant="secondary" size="sm">
        <a href={connectUrl(c.provider)}>{t("signIn.connect")}</a>
      </Button>
    )
  );

  return <Row icon={ICONS[c.provider]} label={name} body={body} action={action} />;
}

function Row({ icon, label, body, action }: { icon?: ReactNode; label: string; body: string; action?: ReactNode }) {
  return (
    <div className="flex items-center gap-4 px-5 py-4 [&+&]:border-t">
      <span className="flex size-5 flex-none items-center justify-center">{icon}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span>{label}</span>
        <span className="text-[13px] text-ink-muted">{body}</span>
      </div>
      {action}
    </div>
  );
}
