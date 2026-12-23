import type { TFunction } from "i18next";
import { isApiError } from "./api-client";

/**
 * Turns a failed request into a sentence. A 4xx looks up
 * "<ns>:errors.<code>" in the feature's strings and falls back to the
 * API's own message; anything else gets a generic line.
 */
export function errorMessage(err: unknown, t: TFunction, ns: string): string {
  if (isApiError(err)) {
    // The per-IP limit is generic; a feature may name its own 429s, such
    // as too_many_emails.
    if (err.status === 429 && err.code === "rate_limited") return t("common:errors.rateLimited");
    if (err.status === 429) return t(`${ns}:errors.${err.code}`, { defaultValue: t("common:errors.rateLimited") });
    if (err.status >= 500) return t("common:errors.generic");
    return t(`${ns}:errors.${err.code}`, { defaultValue: err.message });
  }
  if (err instanceof TypeError) return t("common:errors.network");
  return t("common:errors.generic");
}
