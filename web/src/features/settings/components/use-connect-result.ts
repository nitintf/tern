import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { accountKeys } from "../api/queries";

export type ConnectSearch = { connected?: string; connect_error?: string };

/**
 * The API sends the browser back to /settings?connected=github or
 * ?connect_error=identity_taken after a connect flow. This shows the
 * outcome once, then calls clear to drop it from the URL.
 */
export function useConnectResult(search: ConnectSearch, clear: () => void) {
  const { t } = useTranslation("settings");
  const qc = useQueryClient();
  const { connected, connect_error: error } = search;

  useEffect(() => {
    if (!connected && !error) return;
    if (connected) {
      const provider = t(`signIn.providers.${connected}`, { defaultValue: connected });
      toast.success(t("signIn.connected", { provider }));
    } else {
      toast.error(t(`signIn.connectErrors.${error}`, { defaultValue: t("signIn.connectErrors.failed") }));
    }
    void qc.invalidateQueries({ queryKey: accountKeys.connections() });
    clear();
  }, [connected, error, t, qc, clear]);
}
