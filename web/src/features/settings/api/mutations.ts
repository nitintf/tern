import { mutationOptions, type QueryClient } from "@tanstack/react-query";
import type { Session } from "./types";
import { disconnectProvider, revokeSession } from "./account.api";
import { accountKeys } from "./queries";

/** Signs one other device out, and drops it from the list at once. */
export const revokeSessionMutationOptions = (qc: QueryClient) =>
  mutationOptions({
    mutationKey: [...accountKeys.sessions(), "revoke"],
    mutationFn: (id: string) => revokeSession(id),
    onSuccess: (_, id) =>
      qc.setQueryData<Session[]>(accountKeys.sessions(), (list) => list?.filter((s) => s.id !== id)),
    onSettled: () => qc.invalidateQueries({ queryKey: accountKeys.sessions() }),
  });

export const disconnectMutationOptions = (qc: QueryClient) =>
  mutationOptions({
    mutationKey: [...accountKeys.connections(), "disconnect"],
    mutationFn: (provider: string) => disconnectProvider(provider),
    onSettled: () => qc.invalidateQueries({ queryKey: accountKeys.connections() }),
  });
