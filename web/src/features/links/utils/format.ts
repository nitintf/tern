import type { TFunction } from "i18next";
import type { Link } from "../api/types";

const dateFormat = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", year: "numeric" });
const dateTimeFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });

export const formatDate = (iso: string) => dateFormat.format(new Date(iso));
export const formatDateTime = (iso: string) => dateTimeFormat.format(new Date(iso));

/** "https://tern.li/abc" -> "tern.li/abc", for display. */
export const displayShortUrl = (url: string) => url.replace(/^https?:\/\//, "");

export function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

/** The line under a status badge: when it expires, expired or was disabled. */
/** True when Tern took the link down because Safe Browsing lists its destination. */
export function isBlocked(l: Pick<Link, "status" | "disabled_reason">): boolean {
  return l.status === "disabled" && !!l.disabled_reason && l.disabled_reason !== "owner";
}

export function statusNote(l: Link, t: TFunction): string {
  if (isBlocked(l) && l.disabled_at) return t(`links:statusNote.blocked.${l.disabled_reason}`, { date: formatDate(l.disabled_at) });
  if (l.status === "disabled" && l.disabled_at) return t("links:statusNote.disabled", { date: formatDate(l.disabled_at) });
  if (!l.expires_at) return t("links:statusNote.never");
  const key = l.status === "expired" ? "links:statusNote.expired" : "links:statusNote.expires";
  return t(key, { date: formatDate(l.expires_at) });
}
