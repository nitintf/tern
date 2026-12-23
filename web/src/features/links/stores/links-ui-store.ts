import { create } from "zustand";
import type { LinkStatus } from "../api/types";

export type StatusFilter = "all" | LinkStatus;
export type SortOrder = "newest" | "oldest";

type LinksUIState = {
  search: string;
  status: StatusFilter;
  sort: SortOrder;
  setSearch: (search: string) => void;
  setStatus: (status: StatusFilter) => void;
  toggleSort: () => void;
  resetFilters: () => void;
};

/**
 * How the links list is filtered and sorted. The search box lives in the
 * top bar and the table on the page, so they share it here. The links
 * themselves are server data and live in TanStack Query.
 */
export const useLinksUIStore = create<LinksUIState>()((set) => ({
  search: "",
  status: "all",
  sort: "newest",
  setSearch: (search) => set({ search }),
  setStatus: (status) => set({ status }),
  toggleSort: () => set((s) => ({ sort: s.sort === "newest" ? "oldest" : "newest" })),
  resetFilters: () => set({ search: "", status: "all" }),
}));
