export type LinkStatus = "active" | "expired" | "disabled";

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
};
