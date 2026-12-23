import { api } from "@/lib/api-client";
import type { CreateLinkInput, Link, LinksPage } from "./types";

export const PAGE_SIZE = 25;

export function listLinks({ cursor, signal }: { cursor?: string; signal?: AbortSignal }) {
  const q = new URLSearchParams({ limit: String(PAGE_SIZE) });
  if (cursor) q.set("cursor", cursor);
  return api<LinksPage>(`/links?${q}`, { signal });
}

/**
 * Creates a link. idempotencyKey makes a retried request safe: the API
 * answers a repeat with the first response instead of a second link.
 */
export function createLink(input: CreateLinkInput, idempotencyKey: string) {
  return api<Link>("/links", {
    method: "POST",
    body: input,
    headers: { "Idempotency-Key": idempotencyKey },
  });
}

export const getLink = (code: string, signal?: AbortSignal) =>
  api<Link>(`/links/${encodeURIComponent(code)}`, { signal });

export const disableLink = (code: string) =>
  api<Link>(`/links/${encodeURIComponent(code)}`, { method: "DELETE" });
