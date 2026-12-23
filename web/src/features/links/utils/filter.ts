import type { Link } from "../api/types";
import type { SortOrder, StatusFilter } from "../stores/links-ui-store";

/**
 * Filters and sorts the links loaded so far. The API has no search yet,
 * so this runs in the browser over the loaded pages.
 */
export function filterLinks(links: Link[], status: StatusFilter, search: string, sort: SortOrder): Link[] {
  const q = search.trim().toLowerCase();
  const out = links.filter(
    (l) =>
      (status === "all" || l.status === status) &&
      (!q || l.code.toLowerCase().includes(q) || l.url.toLowerCase().includes(q)),
  );
  // Pages arrive newest first; oldest first is the same list reversed.
  return sort === "oldest" ? out.reverse() : out;
}

export function countByStatus(links: Link[]): Record<StatusFilter, number> {
  const counts: Record<StatusFilter, number> = { all: links.length, active: 0, expired: 0, disabled: 0 };
  for (const l of links) counts[l.status]++;
  return counts;
}
