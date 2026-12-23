/** A round axis maximum at or above v: 1, 1.5, 2, 2.5, 3, 4, 5, 6, 8 x 10^n. */
export function niceMax(v: number): number {
  if (v <= 0) return 1;
  const p = 10 ** Math.floor(Math.log10(v));
  for (const m of [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]) if (m * p >= v) return m * p;
  return 10 * p;
}

/** Shares of the largest bucket (for bar width) and of the total (for the label). */
export function shares(values: number[]) {
  const total = values.reduce((a, b) => a + b, 0) || 1;
  const top = Math.max(...values, 1);
  return values.map((v) => ({ width: (v / top) * 100, percent: Math.round((v / total) * 100) }));
}
