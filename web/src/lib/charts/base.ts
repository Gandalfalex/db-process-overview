// What the charts share: how they look, and how they read the rows.
import { isDark } from "../../theme";
import type { Cell } from "../../types";
import { colorMap, key, PALETTE, RAMP } from "../palette";
import type { ChartData } from "../result";
import { allTimes, dayKey, hhmm, toTime } from "../time";
import { toNum } from "./numbers";

// --- colours

const mode = () => (isDark() ? "dark" : "light");
export const palette = () => PALETTE[mode()];
export const ramp = () => RAMP[mode()];
export const colorsOf = (values: Cell[]) => colorMap(values, mode());
/** A colour of style.css, such as "muted". */
export const css = (name: string) => getComputedStyle(document.documentElement).getPropertyValue("--" + name).trim();

// --- the look

/** What ECharts tells a tooltip about the mark under the pointer. */
export interface Hit {
  name: string;
  value: any;
  data: any;
  dataIndex: number;
  dataType?: string;
  seriesType: string;
  seriesName: string;
  marker: string;
  percent: number;
}

const ESC: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };
export const esc = (s: unknown) => String(s).replace(/[&<>"]/g, (c) => ESC[c]);
export const muted = (s: string) => `<span style="color:${css("muted")}">${s}</span>`;
export const strong = (s: unknown) => `<strong>${esc(s)}</strong>`;
export const lines = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join("<br>");

// a mark whose row has a link opens it (ChartBox)
export const cursor = (d: ChartData) => (d.links ? "pointer" : "default");
export const openHint = (d: ChartData, row: number) => !!d.links?.[row] && muted("click to open");

const box = () => ({
  backgroundColor: css("panel"), borderColor: css("line"), borderWidth: 1,
  textStyle: { color: css("text"), fontSize: 12 }, extraCssText: "border-radius:6px;box-shadow:none;",
});
export const itemTip = (formatter: (p: Hit) => string) => ({ ...box(), trigger: "item", formatter });
export const axisTip = (pointer: "line" | "shadow", formatter?: (ps: Hit[]) => string) => ({
  ...box(), trigger: "axis", axisPointer: { type: pointer }, formatter, valueFormatter: (v: unknown) => v ?? "–",
});

export const legend = () => ({
  top: 0, left: 0, icon: "roundRect", itemWidth: 12, itemHeight: 12, textStyle: { color: css("text") }, inactiveColor: css("line"),
});

function axis({ axisLine, axisLabel, splitLine, ...rest }: any) {
  const line = css("line");
  return {
    ...rest,
    axisTick: { show: false },
    axisLine: { lineStyle: { color: line }, ...axisLine },
    axisLabel: { color: css("muted"), hideOverlap: true, ...axisLabel },
    splitLine: { lineStyle: { color: line, opacity: 0.6 }, ...splitLine },
  };
}

export const ZOOM_FROM = 60; // points; a chart with more can be zoomed

interface Cartesian {
  x: any;
  y: any;
  tooltip: unknown;
  series: unknown[];
  legend?: boolean;
  points?: number; // along x, for zooming
  filterMode?: string; // what zooming does with marks outside
  grid?: object;
}

/** A chart between an x and a y axis. */
export function cartesian(c: Cartesian) {
  const filterMode = c.filterMode ?? "filter";
  const dataZoom = (c.points ?? 0) > ZOOM_FROM
    ? [{ type: "inside", filterMode }, { type: "slider", height: 18, bottom: 4, filterMode }] : [];
  return {
    grid: { left: 8, right: 24, top: c.legend ? 36 : 16, bottom: dataZoom.length ? 32 : 8, containLabel: true, ...c.grid },
    legend: { ...legend(), show: !!c.legend },
    tooltip: c.tooltip,
    xAxis: axis({ splitLine: { show: false }, ...c.x }),
    yAxis: axis(c.y),
    dataZoom,
    series: c.series,
  };
}

// --- the rows

export const col = (d: ChartData, name: string | undefined) => d.columns.indexOf(name ?? "");

/**
 * Categories as short text: times without seconds, as days when all are at
 * midnight, and with the year only when there are several.
 */
export function labels(values: string[]): string[] {
  if (!allTimes(values)) return values;
  const days = values.map((v) => { const t = toTime(v); return t == null ? null : { day: dayKey(t), time: hhmm(t) }; });
  const withTime = days.some((x) => x && x.time !== "00:00");
  const years = new Set(days.flatMap((x) => (x ? [x.day.slice(0, 4)] : [])));
  return days.map((x, i) => (x ? (years.size > 1 ? x.day : x.day.slice(5)) + (withTime ? " " + x.time : "") : values[i]));
}

/** The rows of one colour value, by their index; without a colour column all are in one group. */
export interface Group { value: string; name: string; color: string; rows: number[] }

export function groupsOf(d: ChartData, plain: string, rows: Iterable<number> = d.rows.keys()): Group[] {
  const all = [...rows];
  if (!d.color) return [{ value: "", name: plain, color: palette()[0], rows: all }];
  const ci = col(d, d.color), colors = colorsOf(all.map((i) => d.rows[i][ci]));
  const groups = new Map(colors.order.map((value) => [value, { value, name: `${d.color} ${value}`, color: colors.color(value), rows: [] as number[] }]));
  for (const i of all) groups.get(key(d.rows[i][ci]))!.rows.push(i);
  return [...groups.values()];
}

/** Adds up a column by key; without a column each row counts once. row is the first of a key. */
export function sumBy(d: ChartData, column: string | undefined, keyOf: (r: Cell[]) => string, rows: Iterable<number> = d.rows.keys()) {
  const vi = col(d, column), sums = new Map<string, { value: number; row: number }>();
  for (const row of rows) {
    const r = d.rows[row], v = column ? toNum(r[vi]) : 1, k = keyOf(r);
    if (v == null) continue;
    const sum = sums.get(k);
    if (sum) sum.value += v;
    else sums.set(k, { value: v, row });
  }
  return sums;
}
