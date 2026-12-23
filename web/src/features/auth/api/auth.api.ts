import { api, isApiError } from "@/lib/api-client";
import type { OAuthProvider, StartInput, User, VerifyInput } from "./types";

/** The logged-in user, or null when the session is missing or expired. */
export async function fetchMe(signal?: AbortSignal): Promise<User | null> {
  try {
    return await api<User>("/auth/me", { signal });
  } catch (err) {
    if (isApiError(err, "unauthenticated")) return null;
    throw err;
  }
}

/** Emails a sign-in link and code. Answers the same whether or not the account exists. */
export const startEmailLogin = (input: StartInput) =>
  api<void>("/auth/email/start", { method: "POST", body: input });

/** Signs in with a link's token or a code, creating the account on first sign-in. */
export const verifyEmailLogin = (input: VerifyInput) =>
  api<User>("/auth/email/verify", { method: "POST", body: input });

export const logout = () => api<void>("/auth/logout", { method: "POST" });
export const logoutEverywhere = () => api<void>("/auth/logout-all", { method: "POST" });

/** Where to send the browser to start "Continue with Google / GitHub". */
export const oauthLoginUrl = (provider: OAuthProvider) => `/api/auth/${provider}/login`;
