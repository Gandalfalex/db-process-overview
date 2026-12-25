// The charts between an x and a y axis.
import { graphic } from "echarts/core";
import { xAxisOf } from "../marks";
import { key } from "../palette";
import type { ChartData } from "../result";
import { fmtTime, toTime } from "../time";
import { axisTip, cartesian, col, css, cursor, esc, groupsOf, itemTip, labels, lines, muted, openHint, palette, strong } from "./base";
import { clamp, extent, fmtNum, niceStep, quantile, toNum } from "./numbers";

const FOCUS = { focus: "series" };

/**
 * The values over the categories cats: a series per y column, or one per
 * colour value with equal x summed. undefined: the series has no such row.
 */
function seriesOf(d: ChartData, cats: string[]) {
  if (!d.color) {
    const pal = palette();
    return d.y.map((name, k) => ({ name, color: pal[k % pal.length], values: column(d, name) as (number | null | undefined)[] }));
  }
  const xi = col(d, d.x), yi = col(d, d.y[0]), at = new Map(cats.map((x, i) => [x, i]));
  return groupsOf(d, "").map(({ name, color, rows }) => {
    const values = new Array<number | null | undefined>(cats.length).fill(undefined);
    for (const row of rows) {
      const i = at.get(key(d.rows[row][xi]))!, v = toNum(d.rows[row][yi]);
      values[i] = v == null ? values[i] ?? null : (values[i] ?? 0) + v;
    }
    return { name, color, values };
  });
}

const column = (d: ChartData, name: string) => { const i = col(d, name); return d.rows.map((r) => toNum(r[i])); };

// --- bar: x as categories; stacked with a colour column

export function bar(d: ChartData) {
  const cats = xAxisOf(d).values, over = d.line ?? [], pal = palette();
  const bars = seriesOf(d, cats).map(({ name, color, values }) => ({
    name, type: "bar", data: values, barMaxWidth: 48, emphasis: FOCUS,
    ...(d.color
      ? { stack: "total", itemStyle: { color, borderColor: css("panel"), borderWidth: 1 } }
      : { barGap: "8%", itemStyle: { color, borderRadius: [4, 4, 0, 0] },
        label: { show: cats.length <= 12 && d.y.length === 1 && !over.length, position: "top", color: css("muted"), fontSize: 11 } }),
  }));
  // lines over the bars, on the same scale; with colour the rows of one x
  // repeat the line's value: the first counts
  const xi = col(d, d.x);
  const overlay = over.map((name, k) => {
    let data = column(d, name);
    if (d.color) {
      const first = new Map<string, number>();
      data.forEach((v, i) => { const x = key(d.rows[i][xi]); if (v != null && !first.has(x)) first.set(x, v); });
      data = cats.map((x) => first.get(x) ?? null);
    }
    return {
      name, type: "line", data, showSymbol: cats.length <= 40, symbolSize: 7, lineStyle: { width: 2 }, z: 4,
      itemStyle: { color: k === 0 ? css("text") : pal[(d.y.length + k) % pal.length] }, emphasis: FOCUS,
    };
  });
  return cartesian({
    legend: !!d.color || d.y.length > 1 || over.length > 0, points: cats.length, tooltip: axisTip("shadow"),
    x: { type: "category", data: labels(cats) }, y: { type: "value" }, series: [...bars, ...overlay],
  });
}

// --- line: a time axis when x holds times, else categories

export function line(d: ChartData) {
  const { kind, values: cats } = xAxisOf(d);
  const times = kind === "time" ? cats.map(toTime) : null;
  return cartesian({
    legend: !!d.color || d.y.length > 1, points: cats.length, tooltip: axisTip("line"),
    x: times ? { type: "time" } : { type: "category", data: cats, boundaryGap: false }, y: { type: "value", scale: true },
    series: seriesOf(d, cats).map(({ name, color, values }) => ({
      name, type: "line", showSymbol: d.rows.length <= 40, symbolSize: 8, lineStyle: { width: 2 }, itemStyle: { color }, emphasis: FOCUS,
      // on a time axis a line joins its own rows; the times of the others are no gap in it
      data: times ? values.flatMap((v, i) => (v === undefined ? [] : [[times[i], v]])) : values,
    })),
  });
}

// --- scatter: a point per row

export function scatter(d: ChartData) {
  const xi = col(d, d.x), yi = col(d, d.y[0]), ci = col(d, d.color);
  const { kind } = xAxisOf(d), isTime = kind === "time";
  return cartesian({
    legend: !!d.color, points: d.rows.length, filterMode: "none",
    tooltip: itemTip((p) => {
      const r = d.rows[p.data.row];
      return lines(`${esc(d.y[0])}: ${strong(key(r[yi]))}`, `${esc(d.x)}: ${esc(isTime ? fmtTime(p.value[0]) : key(r[xi]))}`,
        d.color && `${esc(d.color)}: ${esc(key(r[ci]))}`, openHint(d, p.data.row));
    }),
    x: { type: kind, scale: true }, y: { type: "value", scale: true },
    series: groupsOf(d, d.y[0]).map(({ name, color, rows }) => ({
      name, type: "scatter", symbolSize: 8, large: d.rows.length > 2000, cursor: cursor(d),
      itemStyle: { color, opacity: 0.85, borderColor: css("panel"), borderWidth: 1 },
      emphasis: { focus: "series", itemStyle: { opacity: 1 } },
      data: rows.map((row) => ({ value: [(isTime ? toTime : toNum)(d.rows[row][xi]), toNum(d.rows[row][yi])], row })),
    })),
  });
}

// --- timeline: a lane per y value, a bar per row from x to x_end, or to the
// next row's x; the last row without an end is a diamond

function fmtDuration(ms: number) {
  if (ms < 0) return "";
  let s = Math.round(ms / 1000);
  const parts: string[] = [];
  for (const [unit, n] of [["d", 86400], ["h", 3600], ["m", 60], ["s", 1]] as const) {
    if (s >= n) parts.push(Math.floor(s / n) + unit);
    s %= n;
  }
  return parts.slice(0, 2).join(" ") || "0s";
}

function timelineBar(params: any, api: any) {
  const lane = api.value(0), start = api.value(1), end = api.value(2);
  const [x, y] = api.coord([start, lane]), h = Math.min(22, api.size([0, 1])[1] * 0.6);
  const style = { fill: api.visual("color"), stroke: css("panel"), lineWidth: 2 };
  if (Number.isNaN(end)) {
    const r = h / 2;
    return { type: "polygon", shape: { points: [[x, y - r], [x + r, y], [x, y + r], [x - r, y]] }, style };
  }
  const { x: left, y: top, width, height } = params.coordSys;
  const rect = graphic.clipRectByRect({ x, y: y - h / 2, width: Math.max(api.coord([end, lane])[0] - x, 2), height: h }, { x: left, y: top, width, height });
  return rect && { type: "rect", shape: { ...rect, r: 4 }, style };
}

export function timeline(d: ChartData) {
  const xi = col(d, d.x), ei = col(d, d.x_end), yi = col(d, d.y[0]), ci = col(d, d.color);
  const starts = d.rows.map((r) => toTime(r[xi]));
  const order = [...d.rows.keys()].filter((i) => starts[i] != null).sort((a, b) => starts[a]! - starts[b]!);
  const lanes = [...new Set(order.map((i) => key(d.rows[i][yi])))], lane = new Map(lanes.map((v, i) => [v, i]));
  const next = new Map(order.map((row, k) => [row, starts[order[k + 1]]]));
  const end = (row: number) => (d.x_end ? toTime(d.rows[row][ei]) : next.get(row)) ?? NaN;
  const pad = (v: { min: number; max: number }) => Math.max((v.max - v.min) * 0.03, 30000);
  return cartesian({
    legend: !!d.color, points: order.length, filterMode: "weakFilter",
    tooltip: itemTip((p) => {
      const [at, from, to] = p.value, open = Number.isNaN(to);
      return lines(strong(lanes[at]), d.color && `${esc(d.color)}: ${esc(key(d.rows[p.data.row][ci]))}`,
        `${fmtTime(from)} → ${open ? "…" : fmtTime(to)}`, !open && muted(fmtDuration(to - from)), openHint(d, p.data.row));
    }),
    // pad the ends so the diamond of an open last row is not cut in half
    x: { type: "time", splitLine: { show: true }, min: (v: any) => v.min - pad(v), max: (v: any) => v.max + pad(v) },
    // long lane names (order numbers) are cut in the middle: they differ
    // at the end; the tooltip has them in full
    y: { type: "category", data: lanes, inverse: true, splitLine: { show: false },
      axisLabel: { formatter: (v: string) => (v.length > 14 ? v.slice(0, 3) + "…" + v.slice(-8) : v) } },
    series: groupsOf(d, d.y[0], order).map(({ name, color, rows }) => ({
      name, type: "custom", renderItem: timelineBar, encode: { x: [1, 2], y: 0 }, itemStyle: { color }, cursor: cursor(d),
      data: rows.map((row) => ({ value: [lane.get(key(d.rows[row][yi])), starts[row], end(row)], row })),
    })),
  });
}

// --- boxplot: per x value the spread of y: a box from the 25th to the 75th
// percentile, a line at the median, whiskers to the farthest values within
// 1.5 box lengths; values beyond are dots

function boxOf(values: number[]) {
  const s = values.sort((a, b) => a - b);
  if (!s.length) return { box: [], n: 0, outliers: [] };
  const [q1, median, q3] = [0.25, 0.5, 0.75].map((q) => quantile(s, q)), reach = 1.5 * (q3 - q1);
  const lo = s.find((v) => v >= q1 - reach)!, hi = s.findLast((v) => v <= q3 + reach)!;
  return { box: [lo, q1, median, q3, hi], n: s.length, outliers: s.filter((v) => v < lo || v > hi) };
}

export function boxplot(d: ChartData) {
  const xi = col(d, d.x), y = column(d, d.y[0]), values = new Map<string, number[]>();
  d.rows.forEach((r, i) => {
    const x = key(r[xi]), v = y[i];
    if (!values.has(x)) values.set(x, []);
    if (v != null) values.get(x)!.push(v);
  });
  const names = labels([...values.keys()]), boxes = [...values.values()].map(boxOf), [color, dots] = palette();
  return cartesian({
    grid: { top: 36 }, // room for the name of the y axis
    tooltip: itemTip((p) => {
      if (p.seriesType === "scatter") return lines(`${esc(d.x)} ${esc(names[p.value[0]])}`, `${esc(d.y[0])}: ${strong(fmtNum(p.value[1]))} (outlier)`);
      const { box, n } = boxes[p.dataIndex], [lo, q1, median, q3, hi] = box.map(fmtNum);
      return lines(`${strong(names[p.dataIndex])} · ${n} values`, `median ${strong(median)}`, `middle half ${q1} – ${q3}`, muted(`whiskers ${lo} – ${hi}`));
    }),
    x: { type: "category", data: names },
    y: { type: "value", scale: true, name: d.y[0], nameTextStyle: { color: css("muted"), align: "left" } },
    series: [
      { type: "boxplot", data: boxes.map((b) => b.box), boxWidth: [8, 48], itemStyle: { color: color + "33", borderColor: color, borderWidth: 1.5 },
        emphasis: { itemStyle: { borderWidth: 2 } } },
      { type: "scatter", data: boxes.flatMap((b, i) => b.outliers.map((v) => [i, v])), symbolSize: 6, itemStyle: { color: dots, opacity: 0.8 } },
    ],
  });
}

// --- histogram: how many rows fall in each range of x; stacked with a
// colour column

export function histogram(d: ChartData) {
  const xs = column(d, d.x!), rows = [...xs.keys()].filter((i) => xs[i] != null);
  const [min, max] = extent(rows.map((i) => xs[i]!));
  const step = max > min ? niceStep((max - min) / clamp(Math.ceil(Math.sqrt(rows.length)), 5, 30)) : 1;
  const start = Math.floor(min / step) * step, bins = Math.min(200, Math.floor((max - start) / step) + 1);
  const edges = Array.from({ length: bins + 1 }, (_, i) => +(start + i * step).toFixed(10));
  return cartesian({
    legend: !!d.color, grid: { bottom: 28 },
    tooltip: axisTip("shadow", (ps) => lines(`${esc(d.x)} ${edges[ps[0].dataIndex]}–${edges[ps[0].dataIndex + 1]}`,
      ...ps.map((p) => `${p.marker}${esc(p.seriesName)}: ${strong(p.value)}`))),
    x: { type: "category", data: edges.slice(0, -1).map(String), name: d.x, nameLocation: "middle", nameGap: 26, nameTextStyle: { color: css("muted") } },
    y: { type: "value", minInterval: 1 },
    series: groupsOf(d, "rows", rows).map((g) => {
      const counts = new Array<number>(bins).fill(0);
      for (const i of g.rows) counts[Math.min(bins - 1, Math.floor((xs[i]! - start) / step))]++;
      return { name: g.name, type: "bar", stack: "n", data: counts, barCategoryGap: "4%", emphasis: FOCUS,
        itemStyle: { color: g.color, borderColor: css("panel"), borderWidth: d.color ? 1 : 0 } };
    }),
  });
}

// --- candlestick: per x the first, highest, lowest and last value. Blue
// rose, orange fell: whether up is good depends on the number

export function candlestick(d: ChartData) {
  const names = labels(xAxisOf(d).values), [open, high, low, close] = d.y.map((name) => column(d, name)), [up, down] = palette();
  return cartesian({
    points: names.length,
    tooltip: axisTip("line", ([p]) => lines(strong(names[p.dataIndex]), ...d.y.map((name) => `${esc(name)}: ${strong(d.rows[p.dataIndex][col(d, name)] ?? "–")}`))),
    x: { type: "category", data: names }, y: { type: "value", scale: true },
    series: [{
      type: "candlestick", barMaxWidth: 24, itemStyle: { color: up, borderColor: up, color0: down, borderColor0: down },
      data: names.map((_, i) => { const v = [open[i], close[i], low[i], high[i]]; return v.includes(null) ? "-" : v; }),
    }],
  });
}
