import { z } from "zod";
import { ALIAS_MAX, ALIAS_MIN, GENERATED_CODE_LENGTH, URL_MAX } from "@/lib/limits";
import type { CreateLinkInput } from "../api/types";

// Messages are i18n keys; FormMessage translates them.

/** Mirrors the reserved list in internal/link/alias.go. */
const RESERVED = new Set([
  "api", "app", "admin", "dashboard", "settings", "login", "logout", "signup", "account",
  "health", "ready", "metrics", "status", "static", "assets", "docs", "help",
  "about", "terms", "privacy", "www",
]);

/** The alias rules from internal/link/alias.go, as an i18n key or null. */
export function aliasError(alias: string): string | null {
  if (!alias) return "links:validation.aliasRequired";
  if (alias.length < ALIAS_MIN || alias.length > ALIAS_MAX) return "links:validation.aliasLength";
  if (!/^[A-Za-z0-9_-]+$/.test(alias)) return "links:validation.aliasChars";
  if (/^[-_]|[-_]$/.test(alias)) return "links:validation.aliasEdges";
  if (alias.length === GENERATED_CODE_LENGTH && !/[-_]/.test(alias)) return "links:validation.aliasSevenChars";
  if (RESERVED.has(alias.toLowerCase())) return "links:validation.aliasReserved";
  return null;
}

function isHttpUrl(value: string): boolean {
  try {
    const u = new URL(value);
    return (u.protocol === "http:" || u.protocol === "https:") && !!u.host;
  } catch {
    return false;
  }
}

export const urlField = z
  .string()
  .trim()
  .min(1, "links:validation.urlRequired")
  .max(URL_MAX, "links:validation.urlLong")
  .refine(isHttpUrl, "links:validation.urlInvalid");

export const EXPIRY_PRESETS = ["never", "1d", "7d", "30d", "custom"] as const;
export type ExpiryPreset = (typeof EXPIRY_PRESETS)[number];

const PRESET_DAYS: Record<Exclude<ExpiryPreset, "never" | "custom">, number> = { "1d": 1, "7d": 7, "30d": 30 };

/** The expiry a preset means, counted from now. Null means never. */
export function expiryDate(preset: ExpiryPreset, custom: string, now = new Date()): Date | null {
  if (preset === "never") return null;
  if (preset === "custom") return custom ? new Date(custom) : null;
  return new Date(now.getTime() + PRESET_DAYS[preset] * 24 * 60 * 60 * 1000);
}

export const createLinkSchema = z
  .object({
    url: urlField,
    mode: z.enum(["random", "custom"]),
    alias: z.string().trim(),
    expiry: z.enum(EXPIRY_PRESETS),
    /** A datetime-local value, used when expiry is "custom". */
    expiresAt: z.string(),
  })
  .superRefine((v, ctx) => {
    if (v.mode === "custom") {
      const err = aliasError(v.alias);
      if (err) ctx.addIssue({ code: "custom", path: ["alias"], message: err });
    }
    if (v.expiry === "custom") {
      if (!v.expiresAt) ctx.addIssue({ code: "custom", path: ["expiresAt"], message: "links:validation.expiryRequired" });
      else if (new Date(v.expiresAt) <= new Date())
        ctx.addIssue({ code: "custom", path: ["expiresAt"], message: "links:validation.expiryPast" });
    }
  });

export type CreateLinkForm = z.infer<typeof createLinkSchema>;

export const createLinkDefaults: CreateLinkForm = {
  url: "",
  mode: "random",
  alias: "",
  expiry: "never",
  expiresAt: "",
};

/** The request body for the form's values. */
export function toCreateInput(v: CreateLinkForm): CreateLinkInput {
  const expires = expiryDate(v.expiry, v.expiresAt);
  return {
    url: v.url,
    alias: v.mode === "custom" ? v.alias : undefined,
    expires_at: expires?.toISOString(),
  };
}

export const quickCreateSchema = z.object({ url: urlField });
export type QuickCreateForm = z.infer<typeof quickCreateSchema>;
