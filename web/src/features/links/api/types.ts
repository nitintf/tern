export type LinkStatus = "active" | "expired" | "disabled";

/** Why a link is disabled: by its owner, or blocked by Tern for an unsafe destination. */
export type DisabledReason = "owner" | "malware" | "phishing" | "unwanted_software";

/** A short link, as the API returns it. */
export type Link = {
  code: string;
  short_url: string;
  url: string;
  custom: boolean;
  status: LinkStatus;
  created_at: string;
  expires_at?: string;
  disabled_at?: string;
  disabled_reason?: DisabledReason;
} & Targets;

/** Other destinations for visitors on iOS or Android, or in given countries. */
export type Targets = {
  ios?: string;
  android?: string;
  /** ISO country code, such as "DE", to URL. */
  geo?: Record<string, string>;
};

export type LinksPage = {
  links: Link[];
  /** Pass as ?cursor= for the next page. Missing on the last page. */
  next_cursor?: string;
};

export type CreateLinkInput = {
  url: string;
  alias?: string;
  expires_at?: string;
} & Targets;
