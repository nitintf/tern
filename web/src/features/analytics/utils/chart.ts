/** Shares of the largest bucket (for bar width) and of the total (for the label). */
export function shares(values: number[], total = values.reduce((a, b) => a + b, 0)) {
  const top = Math.max(...values, 1);
  return values.map((v) => ({ width: (v / top) * 100, percent: total ? Math.round((v / total) * 100) : 0 }));
}
