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
export function statusNote(l: Link, t: TFunction): string {
  if (l.status === "disabled" && l.disabled_at) return t("links:statusNote.disabled", { date: formatDate(l.disabled_at) });
  if (!l.expires_at) return t("links:statusNote.never");
  const key = l.status === "expired" ? "links:statusNote.expired" : "links:statusNote.expires";
  return t(key, { date: formatDate(l.expires_at) });
}
