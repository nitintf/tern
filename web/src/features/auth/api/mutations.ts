import { mutationOptions, type QueryClient } from "@tanstack/react-query";
import { logout, logoutEverywhere, startEmailLogin, verifyEmailLogin } from "./auth.api";
import { authKeys } from "./queries";
import type { StartInput, VerifyInput } from "./types";

// Each takes the QueryClient, so a successful call can update the cache
// and every component reading the user sees the change at once.

export const startEmailLoginMutationOptions = () =>
  mutationOptions({
    mutationKey: [...authKeys.all, "email-start"],
    mutationFn: (input: StartInput) => startEmailLogin(input),
  });

export const verifyEmailLoginMutationOptions = (qc: QueryClient) =>
  mutationOptions({
    mutationKey: [...authKeys.all, "email-verify"],
    mutationFn: (input: VerifyInput) => verifyEmailLogin(input),
    onSuccess: (user) => qc.setQueryData(authKeys.me(), user),
  });

/** Ends the session. Clears every cached query: nothing of the user's stays. */
export const logoutMutationOptions = (qc: QueryClient, everywhere = false) =>
  mutationOptions({
    mutationKey: [...authKeys.all, everywhere ? "logout-all" : "logout"],
    mutationFn: () => (everywhere ? logoutEverywhere() : logout()),
    onSuccess: () => {
      qc.clear();
      qc.setQueryData(authKeys.me(), null);
    },
  });
