import type { TFunction } from "i18next";
import {
  Bot,
  Compass,
  Cpu,
  Earth,
  ExternalLink,
  Globe,
  HelpCircle,
  Link2,
  type LucideIcon,
  MapPin,
  Monitor,
  MousePointerClick,
  QrCode,
  Smartphone,
  Tablet,
} from "lucide-react";
import { SHORT_DOMAIN } from "@/lib/config";
import type { Dimension } from "../api/types";

const regions = new Intl.DisplayNames(undefined, { type: "region" });

/** The country's name, such as "India" for IN; the code if unknown. */
export function countryName(code: string): string {
  try {
    return regions.of(code) ?? code;
  } catch {
    return code;
  }
}

/** The flag emoji for a two-letter country code: regional indicator letters. */
export function flag(code: string): string {
  if (!/^[A-Z]{2}$/.test(code)) return "";
  return String.fromCodePoint(...[...code].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65));
}

/**
 * Splits a city or region value, "IN|Mumbai", into its country and name.
 * The API joins them because names repeat across countries.
 */
export function splitPlace(value: string): { country: string; name: string } {
  const i = value.indexOf("|");
  return i < 0 ? { country: "", name: value } : { country: value.slice(0, i), name: value.slice(i + 1) };
}

/** The country code a row's flag shows, if it has one. */
function flagOf(d: Dimension, name: string): string {
  if (d === "country") return name;
  if (d === "city" || d === "region") return splitPlace(name).country;
  return "";
}

/** How a stored value reads in the dashboard. */
export function bucketLabel(d: Dimension, name: string, t: TFunction): string {
  if (!name) return t(`analytics:none.${d}`);
  switch (d) {
    case "country":
      return countryName(name);
    case "city":
    case "region": {
      const p = splitPlace(name);
      return p.country ? `${p.name}, ${countryName(p.country)}` : p.name;
    }
    case "continent":
      return t(`analytics:continent.${name}`, { defaultValue: name });
    case "trigger":
      return t(`analytics:trigger.${name}`, { defaultValue: name });
    case "link":
      return `${SHORT_DOMAIN}/${name}`;
    case "destination":
      return name.replace(/^https?:\/\//, "").replace(/\/$/, "");
    default:
      return name;
  }
}

const DEVICE_ICONS: Record<string, LucideIcon> = { Desktop: Monitor, Mobile: Smartphone, Tablet, Bot };

/** The icon in front of a breakdown row; a flag for countries. */
export function BucketIcon({ d, name }: { d: Dimension; name: string }) {
  const cc = flagOf(d, name);
  if (cc && flag(cc)) {
    return (
      <span className="w-4 flex-none text-center text-[15px] leading-none" aria-hidden="true">
        {flag(cc)}
      </span>
    );
  }
  if (d === "continent") return <Earth className="size-4 flex-none text-ink-muted" aria-hidden="true" />;
  if (d === "city" || d === "region") return <MapPin className="size-4 flex-none text-ink-muted" aria-hidden="true" />;
  const Icon: LucideIcon =
    d === "device"
      ? (DEVICE_ICONS[name] ?? HelpCircle)
      : d === "trigger"
        ? name === "qr"
          ? QrCode
          : MousePointerClick
        : d === "referrer"
          ? name
            ? Globe
            : Link2
          : d === "browser"
            ? Compass
            : d === "os"
              ? Cpu
              : d === "destination"
                ? ExternalLink
                : d === "link"
                  ? Link2
                  : Globe;
  return <Icon className="size-4 flex-none text-ink-muted" aria-hidden="true" />;
}
