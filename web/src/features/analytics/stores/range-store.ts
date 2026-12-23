import { create } from "zustand";

export const RANGES = [7, 30, 90] as const;
export type RangeDays = (typeof RANGES)[number];

type RangeState = { days: RangeDays; setDays: (days: RangeDays) => void };

/** The time range picked on the overview, analytics and link pages. */
export const useRangeStore = create<RangeState>()((set) => ({
  days: 30,
  setDays: (days) => set({ days }),
}));
