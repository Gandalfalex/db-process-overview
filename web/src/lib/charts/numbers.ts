import type { Cell } from "../../types";

/** A cell as a number; null for NULL and for anything that is not one. */
export function toNum(s: Cell | undefined): number | null {
  const n = s == null || s === "" ? NaN : Number(s);
  return Number.isFinite(n) ? n : null;
}

export const fmtNum = (v: number | null | undefined) => (v == null ? "–" : String(+v.toFixed(Number.isInteger(v) ? 0 : 2)));

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** The smallest and largest value, at least as wide as lo to hi if given; 0 to 0 for no values. */
export function extent(values: Iterable<number>, lo = Infinity, hi = -Infinity): [number, number] {
  for (const v of values) {
    if (v < lo) lo = v;
    if (v > hi) hi = v;
  }
  return lo <= hi ? [lo, hi] : [0, 0];
}

/** Rounds a step up to 1, 2, 2.5 or 5 times a power of ten. */
export function niceStep(raw: number) {
  const p = 10 ** Math.floor(Math.log10(raw)), f = raw / p;
  return ([1, 2, 2.5, 5].find((x) => f <= x) ?? 10) * p;
}

/** The quantile of sorted numbers, linear between neighbours. */
export function quantile(sorted: number[], q: number) {
  const pos = (sorted.length - 1) * q, i = Math.floor(pos);
  return i + 1 < sorted.length ? sorted[i] + (sorted[i + 1] - sorted[i]) * (pos - i) : sorted[i];
}
