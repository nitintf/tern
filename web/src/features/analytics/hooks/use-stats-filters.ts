import { useNavigate, useSearch } from "@tanstack/react-router";
import { useCallback, useMemo } from "react";
import { DIMENSIONS, type Dimension, type Filters } from "../api/types";

type Search = Record<string, unknown>;

/**
 * The stats filters, kept in the page's URL (?country=IN&device=Mobile),
 * so a filtered view can be bookmarked and shared, and Back undoes a filter.
 */
export function useStatsFilters() {
  const search = useSearch({ strict: false }) as Search;
  const navigate = useNavigate();

  const filters = useMemo(() => {
    const out: Filters = {};
    for (const d of DIMENSIONS) {
      const v = search[d];
      // The router parses ?link=1234567 as a number.
      if (typeof v === "string" || typeof v === "number") out[d] = String(v);
    }
    return out;
  }, [search]);

  const update = useCallback(
    (change: (prev: Search) => Search) =>
      void navigate({ to: ".", search: change as never, resetScroll: false }),
    [navigate],
  );

  /** Sets a filter, or clears it when value is undefined or already set. */
  const toggle = useCallback(
    (d: Dimension, value?: string) =>
      update((prev) => ({ ...prev, [d]: value === undefined || String(prev[d]) === value ? undefined : value })),
    [update],
  );

  const clear = useCallback(
    () => update((prev) => Object.fromEntries(Object.entries(prev).filter(([k]) => !(DIMENSIONS as readonly string[]).includes(k)))),
    [update],
  );

  return { filters, toggle, clear };
}
