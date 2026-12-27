import { create } from "zustand";
import { persist } from "zustand/middleware";
import type { Interval } from "../api/types";

type RangeState = {
  interval: Interval;
  setInterval: (interval: Interval) => void;
  /** Draw the period before under the chart. */
  compare: boolean;
  setCompare: (compare: boolean) => void;
};

/** The period picked on the overview, analytics and link pages; kept across visits. */
export const useRangeStore = create<RangeState>()(
  persist(
    (set) => ({
      interval: "30d",
      setInterval: (interval) => set({ interval }),
      compare: false,
      setCompare: (compare) => set({ compare }),
    }),
    { name: "tern-analytics-range" },
  ),
);

const HOUR = 60 * 60 * 1000;

/** How far back an interval reaches, in milliseconds; Infinity for all time. */
export function intervalMs(interval: Interval): number {
  return { "24h": 24 * HOUR, "7d": 7 * 24 * HOUR, "30d": 30 * 24 * HOUR, "90d": 90 * 24 * HOUR, "1y": 365 * 24 * HOUR, all: Infinity }[
    interval
  ];
}
