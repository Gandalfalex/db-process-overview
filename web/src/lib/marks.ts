import type { Cell, Mark } from "../types";
import type { ChartData } from "./result";
import { allTimes, nextDay, toTime } from "./time";
import { key } from "./palette";

// Where marks (limits, outages, the picked time range) and a time range
// dragged by the user sit on a chart's x axis.

export interface XAxis { kind: "time" | "value" | "category"; values: string[] } // values: the categories, in order

const xs = (d: ChartData) => { const i = d.columns.indexOf(d.x ?? ""); return d.rows.map((r) => r[i] as Cell); };

/** The x axis lib/charts.ts draws for d. */
export function xAxisOf(d: ChartData): XAxis {
  const all = xs(d);
  if (d.type === "timeline") return { kind: "time", values: [] };
  if (d.type === "scatter") return { kind: allTimes(all) ? "time" : "value", values: [] };
  if (d.type === "line" && allTimes(all)) return { kind: "time", values: [] };
  const cats = all.map(key);
  return { kind: "category", values: d.color ? [...new Set(cats)] : cats };
}

/** A line (to is null) or a band, in axis positions: a time, a number, or a category's index. */
export interface Placed { axis: "x" | "y"; from: number; to: number | null; label: string; picked?: boolean }

function place(axis: XAxis, at: string[]): [number, number | null] | null {
  if (axis.kind !== "category") {
    const read = (v: string) => (axis.kind === "time" ? toTime(v) : Number(v));
    const from = read(at[0]), to = at.length > 1 ? read(at[1]) : null;
    return from == null || Number.isNaN(from) || (at.length > 1 && (to == null || Number.isNaN(to))) ? null : [from, to];
  }
  const times = axis.values.map(toTime), t = at.map(toTime);
  if (allTimes(axis.values) && t.every((x) => x != null)) {
    // buckets: a line goes to the one that holds its time, a band covers
    // those that begin in it
    const last = lastIndex(times, (x) => x <= t[0]!);
    if (at.length === 1) return last < 0 || t[0]! >= times[last]! + step(times) ? null : [last, null];
    const first = times.findIndex((x) => x != null && x >= t[0]!), end = lastIndex(times, (x) => x < t[1]!);
    return first < 0 || end < first ? null : [first, end];
  }
  const i = axis.values.indexOf(at[0]), j = at.length > 1 ? axis.values.indexOf(at[1]) : null;
  return i < 0 || (j != null && j < i) ? null : [i, j];
}

function lastIndex(times: (number | null)[], ok: (t: number) => boolean) {
  for (let i = times.length - 1; i >= 0; i--) if (times[i] != null && ok(times[i]!)) return i;
  return -1;
}

/** The width of a bucket: the smallest gap between two of them. */
function step(times: (number | null)[]) {
  const t = [...new Set(times.filter((x) => x != null) as number[])].sort((a, b) => a - b);
  let min = Infinity;
  for (let i = 1; i < t.length; i++) min = Math.min(min, t[i] - t[i - 1]);
  return Number.isFinite(min) ? min : 86400000;
}

/** The marks of a chart that have a place on it. */
export function placedMarks(d: ChartData): Placed[] {
  const axis = xAxisOf(d), out: Placed[] = [];
  const add = (m: Mark, picked: boolean) => {
    const label = m.label ?? "";
    if (m.y?.length) out.push({ axis: "y", from: Number(m.y[0]), to: m.y.length > 1 ? Number(m.y[1]) : null, label });
    else if (m.x?.length) {
      const at = place(axis, m.x);
      if (at) out.push({ axis: "x", from: at[0], to: at[1], label, picked });
    }
  };
  for (const m of d.marks ?? []) add(m, false);
  if (d.picked) add({ x: d.picked, label: "picked" }, true);
  return out;
}

const PICKABLE = new Set(["bar", "line", "scatter", "timeline", "candlestick"]);

/** Whether a time range can be picked on d: its x axis must hold times. */
export const canPick = (d: ChartData) => PICKABLE.has(d.type) && allTimes(xs(d));

/** The times behind a dragged part of the x axis; to is where it ends, exclusive. */
export function pickedTimes(d: ChartData, [a, b]: [number, number]): [number, number] | null {
  const axis = xAxisOf(d);
  if (axis.kind === "time") return b > a ? [a, b] : null;
  const times = axis.values.map(toTime);
  const i = Math.max(0, Math.round(a)), j = Math.min(times.length - 1, Math.round(b));
  const from = times[i], last = times[j];
  if (from == null || last == null || last < from) return null;
  const width = step(times);
  // a day is not always 24 hours
  return [from, times[j + 1] ?? (width >= 82800000 && width <= 90000000 ? nextDay(last) : last + width)];
}
