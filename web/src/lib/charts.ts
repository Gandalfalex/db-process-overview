// Builds the ECharts options of every chart type from the rows of a result.
import { graphic } from "echarts/core";
import { isDark } from "../theme";
import type { Cell } from "../types";
import { spread } from "./graph";
import { canPick, placedMarks, xAxisOf, type Placed } from "./marks";
import { PALETTE, RAMP, colorMap as mapColors, compareValues, key, type Mode } from "./palette";
import type { ChartData } from "./result";
import { allTimes, dayKey, fmtTime, p2, toTime } from "./time";

const mode = (): Mode => (isDark() ? "dark" : "light");
const cssVar = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
const colorMap = (values: Cell[]) => mapColors(values, mode());

// --- values

const toNum = (s: Cell | undefined): number | null => (s == null || s === "" ? null : Number(s));

// labels formats categories: times compactly (dates only when every value
// is at midnight, else month-day and time), anything else as it is.
function labels(values: string[]): string[] {
  if (!allTimes(values)) return values;
  const ts = values.map(toTime);
  const midnight = ts.every((t) => t == null || new Date(t).getHours() + new Date(t).getMinutes() === 0);
  return ts.map((t, i) => {
    if (t == null) return key(values[i]);
    const d = new Date(t);
    const day = `${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
    return midnight ? day : `${day} ${p2(d.getHours())}:${p2(d.getMinutes())}`;
  });
}

function fmtDuration(ms: number | null) {
  if (ms == null || ms < 0) return "";
  let s = Math.round(ms / 1000);
  const parts = [];
  for (const [unit, n] of [["d", 86400], ["h", 3600], ["m", 60]] as const) {
    if (s >= n) { parts.push(Math.floor(s / n) + unit); s %= n; }
  }
  if (s || !parts.length) parts.push(s + "s");
  return parts.slice(0, 2).join(" ");
}

const ESC: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };
const esc = (s: unknown) => String(s).replace(/[&<>"]/g, (c) => ESC[c]);
const muted = (s: string) => `<span style="color:${cssVar("--muted")}">${s}</span>`;

// --- shared look

function base() {
  const text = cssVar("--text"), line = cssVar("--line"), panel = cssVar("--panel");
  return {
    backgroundColor: "transparent",
    textStyle: { fontFamily: "system-ui, -apple-system, Segoe UI, sans-serif", color: text },
    grid: { left: 8, right: 24, top: 36, bottom: 8, containLabel: true },
    tooltip: {
      backgroundColor: panel, borderColor: line, borderWidth: 1,
      textStyle: { color: text, fontSize: 12 }, extraCssText: "border-radius:6px;box-shadow:none;",
    },
    legend: { top: 0, left: 0, icon: "roundRect", itemWidth: 12, itemHeight: 12, textStyle: { color: text },
      inactiveColor: line },
    axis: {
      axisLine: { lineStyle: { color: line } },
      axisTick: { show: false },
      axisLabel: { color: cssVar("--muted"), hideOverlap: true },
      splitLine: { lineStyle: { color: line, opacity: 0.6 } },
    },
  };
}

// axis merges extra into the shared axis look, one level deep, so an
// override like splitLine: { show: true } keeps the themed line colour.
type Base = ReturnType<typeof base>;

function axis(b: Base, extra: any) {
  const out: any = { ...b.axis, ...extra };
  for (const k of ["axisLine", "axisLabel", "splitLine"] as const) out[k] = { ...b.axis[k], ...(extra[k] || {}) };
  return out;
}

function zoom(points: number): any[] {
  return points > 60 ? [{ type: "inside" }, { type: "slider", height: 18, bottom: 4 }] : [];
}

function grid(b: Base, legend: boolean, z: any[]) {
  return { ...b.grid, top: legend ? 36 : 16, bottom: z.length ? 32 : 8 };
}

const col = (d: ChartData, name: string | undefined) => d.columns.indexOf(name ?? "");

// pivot turns long rows (x, color, y) into one series per colour value over
// the distinct x values, summing duplicates.
function pivot(d: ChartData) {
  const xi = col(d, d.x), yi = col(d, d.y[0]), ci = col(d, d.color);
  const xs: string[] = [];
  const seen = new Map<string, number>();
  for (const r of d.rows) {
    const x = key(r[xi]);
    if (!seen.has(x)) { seen.set(x, xs.length); xs.push(x); }
  }
  const colors = colorMap(d.rows.map((r) => r[ci]));
  const groups = new Map(colors.order.map((g) => [g, new Array<number | null>(xs.length).fill(null)]));
  for (const r of d.rows) {
    const arr = groups.get(key(r[ci]))!, i = seen.get(key(r[xi]))!, v = toNum(r[yi]);
    if (v != null) arr[i] = (arr[i] ?? 0) + v;
  }
  return { xs, colors, groups };
}

// --- bar: x as categories; one series per y column, or stacked per colour

function barOption(d: ChartData) {
  const b = base();
  const pal = PALETTE[mode()];
  const xi = col(d, d.x);
  let cats: string[], series, legend: boolean;
  if (d.color) {
    const pv = pivot(d);
    cats = pv.xs;
    legend = true;
    series = pv.colors.order.map((g) => ({
      name: `${d.color} ${g}`, type: "bar", stack: "total", data: pv.groups.get(g),
      itemStyle: { color: pv.colors.color(g), borderColor: cssVar("--panel"), borderWidth: 1 },
      barMaxWidth: 48, emphasis: { focus: "series" },
    }));
  } else {
    cats = d.rows.map((r) => key(r[xi]));
    legend = d.y.length > 1;
    series = d.y.map((name, k) => ({
      name, type: "bar", data: d.rows.map((r) => toNum(r[col(d, name)])),
      itemStyle: { color: pal[k % pal.length], borderRadius: [4, 4, 0, 0] },
      barMaxWidth: 48, barGap: "8%",
      label: { show: d.rows.length <= 12 && d.y.length === 1 && !d.line?.length, position: "top", color: cssVar("--muted"), fontSize: 11 },
      emphasis: { focus: "series" },
    }));
  }
  // lines over the bars, on the same scale; with colour the rows of one x
  // repeat the line's value: the first counts
  const lines = d.line ?? [];
  if (lines.length) legend = true;
  const overlay = lines.map((name, k) => {
    const li = col(d, name), first = new Map<string, number | null>();
    for (const r of d.rows) if (first.get(key(r[xi])) == null) first.set(key(r[xi]), toNum(r[li]));
    return {
      name, type: "line", data: d.color ? cats.map((x) => first.get(x) ?? null) : d.rows.map((r) => toNum(r[li])),
      showSymbol: cats.length <= 40, symbolSize: 7, lineStyle: { width: 2 }, z: 4,
      itemStyle: { color: k === 0 ? cssVar("--text") : pal[(d.y.length + k) % pal.length] }, emphasis: { focus: "series" },
    };
  });
  const z = zoom(cats.length);
  return {
    ...b,
    grid: grid(b, legend, z),
    legend: { ...b.legend, show: legend },
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "shadow" },
      valueFormatter: (v: unknown) => (v == null ? "–" : v) },
    xAxis: axis(b, { type: "category", data: labels(cats), splitLine: { show: false } }),
    yAxis: axis(b, { type: "value" }),
    dataZoom: z,
    series: [...series, ...overlay],
  };
}

// --- line: time axis when x holds times, else categories; one line per y
// column, or per colour value

function lineOption(d: ChartData) {
  const b = base();
  const pal = PALETTE[mode()];
  const xi = col(d, d.x);
  const isTime = allTimes(d.rows.map((r) => r[xi]));
  const many = d.rows.length > 40;
  const style = (color: string) => ({
    type: "line", showSymbol: !many, symbolSize: 8, connectNulls: false,
    lineStyle: { width: 2 }, itemStyle: { color }, emphasis: { focus: "series" },
  });
  let series, cats: string[], legend: boolean;
  if (d.color) {
    const pv = pivot(d);
    legend = true;
    cats = pv.xs;
    series = pv.colors.order.map((g) => ({
      ...style(pv.colors.color(g)), name: `${d.color} ${g}`,
      data: pv.groups.get(g)!.map((v, i) => (isTime ? [toTime(pv.xs[i]), v] : v)),
    }));
  } else {
    legend = d.y.length > 1;
    cats = d.rows.map((r) => key(r[xi]));
    series = d.y.map((name, k) => ({
      ...style(pal[k % pal.length]), name,
      data: d.rows.map((r) => (isTime ? [toTime(r[xi]), toNum(r[col(d, name)])] : toNum(r[col(d, name)]))),
    }));
  }
  const z = zoom(cats.length);
  return {
    ...b,
    grid: grid(b, legend, z),
    legend: { ...b.legend, show: legend },
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "line" },
      valueFormatter: (v: unknown) => (v == null ? "–" : v) },
    xAxis: isTime
      ? axis(b, { type: "time", splitLine: { show: false } })
      : axis(b, { type: "category", data: cats, boundaryGap: false, splitLine: { show: false } }),
    yAxis: axis(b, { type: "value", scale: true }),
    dataZoom: z,
    series,
  };
}

// --- scatter: one point per row; x time or number, y number, colour per
// value. With a link, clicking a point opens the linked query.

function scatterOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), ci = d.color ? col(d, d.color) : -1;
  const isTime = allTimes(d.rows.map((r) => r[xi]));
  const colors = ci >= 0 ? colorMap(d.rows.map((r) => r[ci])) : null;
  const groups = colors ? colors.order : ["all"];
  const series = groups.map((g) => ({
    name: colors ? `${d.color} ${g}` : d.y[0],
    type: "scatter", symbolSize: 8, large: d.rows.length > 2000,
    itemStyle: { color: colors ? colors.color(g) : PALETTE[mode()][0], opacity: 0.85,
      borderColor: cssVar("--panel"), borderWidth: 1 },
    emphasis: { focus: "series", itemStyle: { opacity: 1 } },
    cursor: d.links ? "pointer" : "default",
    data: d.rows
      .map((r, i) => ({ r, i }))
      .filter(({ r }) => !colors || key(r[ci]) === g)
      .map(({ r, i }) => ({ value: [isTime ? toTime(r[xi]) : toNum(r[xi]), toNum(r[yi])], row: i })),
  }));
  const z = zoom(d.rows.length);
  return {
    ...b,
    grid: grid(b, !!colors, z),
    legend: { ...b.legend, show: !!colors },
    tooltip: {
      ...b.tooltip, trigger: "item",
      formatter: (p: any) => {
        const r = d.rows[p.data.row];
        const lines = [`${esc(d.y[0])}: <strong>${esc(key(r[yi]))}</strong>`,
          `${esc(d.x)}: ${esc(isTime ? fmtTime(p.value[0]) : key(r[xi]))}`];
        if (colors) lines.push(`${esc(d.color)}: ${esc(key(r[ci]))}`);
        if (d.links?.[p.data.row]) lines.push(muted("click to open"));
        return lines.join("<br>");
      },
    },
    xAxis: axis(b, { type: isTime ? "time" : "value", scale: true, splitLine: { show: false } }),
    yAxis: axis(b, { type: "value", scale: true }),
    dataZoom: z.map((x) => ({ ...x, filterMode: "none" })),
    series,
  };
}

// --- heatmap: x and y as sorted categories, value as colour

function heatmapOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), vi = col(d, d.value);
  const xs = [...new Set(d.rows.map((r) => key(r[xi])))].sort(compareValues);
  const ys = [...new Set(d.rows.map((r) => key(r[yi])))].sort(compareValues);
  const cells = d.rows.map((r) => [xs.indexOf(key(r[xi])), ys.indexOf(key(r[yi])), toNum(r[vi])] as const);
  const vals = cells.map((v) => v[2]).filter((v) => v != null) as number[];
  const lo = Math.min(0, ...vals), hi = Math.max(1, ...vals);
  // cell text: light on the strong end of the ramp, dark on the weak end
  // (the ramp runs dark-to-light in dark mode, so the ends swap)
  const strong = (v: number | null) => v != null && (v - lo) / (hi - lo) > 0.55;
  const ink = (v: number | null) => (strong(v) === !isDark() ? "#ffffff" : "#1d1d1b");
  const data = cells.map((c) => ({ value: c, label: { color: ink(c[2]) } }));
  const xl = labels(xs), yl = labels(ys);
  return {
    ...b,
    grid: { ...b.grid, top: 8, bottom: 44 },
    tooltip: {
      ...b.tooltip, trigger: "item",
      formatter: (p: any) => `${esc(d.y[0])} ${esc(yl[p.value[1]])} · ${esc(d.x)} ${esc(xl[p.value[0]])}<br>` +
        `${esc(d.value)}: <strong>${esc(p.value[2] ?? "–")}</strong>`,
    },
    xAxis: axis(b, { type: "category", data: xl, splitLine: { show: false }, axisLine: { show: false } }),
    yAxis: axis(b, { type: "category", data: yl, inverse: true, splitLine: { show: false }, axisLine: { show: false } }),
    visualMap: {
      type: "continuous", min: lo, max: hi, calculable: false,
      orient: "horizontal", left: 0, bottom: 0, itemHeight: 160, itemWidth: 10,
      text: [String(hi), String(lo)], textGap: 8, textStyle: { color: cssVar("--muted"), fontSize: 11 },
      inRange: { color: RAMP[mode()] },
    },
    series: [{
      type: "heatmap", data,
      itemStyle: { borderColor: cssVar("--panel"), borderWidth: 2, borderRadius: 3 },
      label: { show: xs.length * ys.length <= 240 && xs.length <= 30, fontSize: 10,
        formatter: (p: any) => (p.value[2] == null || p.value[2] === 0 ? "" : p.value[2]) },
      emphasis: { itemStyle: { borderColor: cssVar("--text"), borderWidth: 1 } },
    }],
  };
}

// --- timeline: one lane per y value, a bar per row from x to x_end (or to
// the next row's x); the last row without an end is a diamond.

function timelineOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), ei = d.x_end ? col(d, d.x_end) : -1;
  const yi = col(d, d.y[0]), ci = d.color ? col(d, d.color) : -1;

  const rows = d.rows
    .map((r, i) => ({ r, i, start: toTime(r[xi])!, end: null as number | null, lane: 0 }))
    .filter((e) => e.start != null)
    .sort((a, b) => a.start - b.start);
  rows.forEach((e, i) => {
    e.end = ei >= 0 ? toTime(e.r[ei]) : i + 1 < rows.length ? rows[i + 1].start : null;
  });

  const lanes: string[] = [];
  for (const e of rows) {
    const lane = key(e.r[yi]);
    if (!lanes.includes(lane)) lanes.push(lane);
    e.lane = lanes.indexOf(lane);
  }
  const colors = ci >= 0 ? colorMap(rows.map((e) => e.r[ci])) : null;
  const groups = colors ? colors.order : ["all"];

  const renderItem = (params: any, api: any) => {
    const lane = api.value(0), start = api.value(1), end = api.value(2);
    const [x0, yc] = api.coord([start, lane]);
    const h = Math.min(22, api.size([0, 1])[1] * 0.6);
    const fill = api.visual("color");
    if (Number.isNaN(end) || end == null) {
      const r = h / 2;
      return { type: "polygon", shape: { points: [[x0, yc - r], [x0 + r, yc], [x0, yc + r], [x0 - r, yc]] },
        style: { fill, stroke: cssVar("--panel"), lineWidth: 2 } };
    }
    const [x1] = api.coord([end, lane]);
    const rect = graphic.clipRectByRect(
      { x: x0, y: yc - h / 2, width: Math.max(x1 - x0, 2), height: h },
      { x: params.coordSys.x, y: params.coordSys.y, width: params.coordSys.width, height: params.coordSys.height });
    return rect && { type: "rect", shape: { ...rect, r: 4 }, style: { fill, stroke: cssVar("--panel"), lineWidth: 2 } };
  };

  const series = groups.map((g) => ({
    name: colors ? `${d.color} ${g}` : d.y[0],
    type: "custom", renderItem, encode: { x: [1, 2], y: 0 },
    itemStyle: { color: colors ? colors.color(g) : PALETTE[mode()][0] },
    cursor: d.links ? "pointer" : "default",
    data: rows
      .filter((e) => !colors || key(e.r[ci]) === g)
      .map((e) => ({ value: [e.lane, e.start, e.end ?? NaN], row: e.i })),
  }));

  const z = zoom(rows.length);
  return {
    ...b,
    grid: grid(b, !!colors, z),
    legend: { ...b.legend, show: !!colors },
    tooltip: {
      ...b.tooltip, trigger: "item",
      formatter: (p: any) => {
        const [lane, start, end] = p.value;
        const r = d.rows[p.data.row];
        const lines = [`<strong>${esc(lanes[lane])}</strong>`];
        if (colors) lines.push(`${esc(d.color)}: ${esc(key(r[ci]))}`);
        lines.push(`${fmtTime(start)} → ${Number.isNaN(end) ? "…" : fmtTime(end)}`);
        if (!Number.isNaN(end)) lines.push(muted(fmtDuration(end - start)));
        return lines.join("<br>");
      },
    },
    // pad the ends so the diamond of an open last row is not cut in half
    xAxis: axis(b, { type: "time", splitLine: { show: true },
      min: (v: any) => v.min - Math.max((v.max - v.min) * 0.03, 30000),
      max: (v: any) => v.max + Math.max((v.max - v.min) * 0.03, 30000) }),
    // long lane names (order numbers) are cut in the middle: they differ
    // at the end; the tooltip has them in full
    yAxis: axis(b, { type: "category", data: lanes, inverse: true, splitLine: { show: false },
      axisLabel: { formatter: (v: string) => (v.length > 14 ? v.slice(0, 3) + "…" + v.slice(-8) : v) } }),
    dataZoom: z.map((x) => ({ ...x, filterMode: "weakFilter" })),
    series,
  };
}

// --- pie: share per x value as a donut, total in the middle. Slices keep
// the colour of their value; past 32 they share the grey.

function pieOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]);
  const sums = new Map<string, number>(), first = new Map<string, number>();
  d.rows.forEach((r, i) => {
    const k = key(r[xi]), v = toNum(r[yi]);
    if (!first.has(k)) first.set(k, i);
    if (v != null) sums.set(k, (sums.get(k) ?? 0) + v);
  });
  const colors = colorMap([...sums.keys()]);
  const total = [...sums.values()].reduce((a, v) => a + v, 0);
  const shown = labels(colors.order);
  const data = colors.order.map((k, i) => ({
    name: String(shown[i]), value: sums.get(k), row: first.get(k),
    itemStyle: { color: colors.color(k) },
  }));
  return {
    ...b,
    title: { text: fmtNum(total), subtext: d.y[0], left: "center", top: 104,
      textStyle: { color: cssVar("--text"), fontSize: 22, fontWeight: 600 },
      subtextStyle: { color: cssVar("--muted"), fontSize: 11 }, itemGap: 2 },
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => `${esc(d.x)} <strong>${esc(p.name)}</strong><br>${esc(d.y[0])}: ${esc(fmtNum(p.value))} · ${p.percent}%` +
        (d.links?.[p.data.row] ? "<br>" + muted("click to open") : "") },
    // names and shares sit in the legend below: outside labels do not fit
    // a narrow panel
    legend: { ...b.legend, top: "auto", bottom: 0, left: "center", itemGap: 12,
      formatter: (name: string) => { const v = data.find((x) => x.name === name)?.value ?? 0;
        return `${name}  ${total ? Math.round((v / total) * 100) : 0}%`; } },
    series: [{
      type: "pie", radius: [70, 108], center: ["50%", 130], data,
      cursor: d.links ? "pointer" : "default",
      itemStyle: { borderColor: cssVar("--panel"), borderWidth: 2, borderRadius: 4 },
      label: { show: false }, labelLine: { show: false },
      emphasis: { scaleSize: 4 },
    }],
  };
}

const fmtNum = (v: number | null | undefined) => (v == null ? "–" : Number.isInteger(v) ? String(v) : String(+v.toFixed(2)));

// --- sankey: flows from x to y, as wide as value. ECharts needs a graph
// without cycles: the weakest transitions that lead back to an earlier
// state are left out, and the chart says how many.

function sankeyOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), vi = col(d, d.value);
  const sums = new Map<string, number>();
  for (const r of d.rows) {
    const from = String(key(r[xi])), to = String(key(r[yi])), v = toNum(r[vi]);
    if (v == null || v <= 0) continue;
    const k = JSON.stringify([from, to]);
    sums.set(k, (sums.get(k) ?? 0) + v);
  }
  const edges = [...sums].map(([k, value]) => { const [source, target]: string[] = JSON.parse(k); return { source, target, value }; })
    .sort((a, b) => b.value - a.value);
  const out = new Map<string, string[]>(), links: typeof edges = [];
  const reaches = (from: string, to: string, seen = new Set<string>()): boolean => {
    if (from === to) return true;
    if (seen.has(from)) return false;
    seen.add(from);
    return (out.get(from) || []).some((n) => reaches(n, to, seen));
  };
  let dropped = 0;
  for (const e of edges) {
    if (reaches(e.target, e.source)) { dropped++; continue; } // would close a cycle
    out.set(e.source, [...(out.get(e.source) || []), e.target]);
    links.push(e);
  }
  const names = [...new Set(links.flatMap((e) => [e.source, e.target]))];
  const colors = colorMap(names);
  return {
    ...b,
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => p.dataType === "edge"
        ? `${esc(p.data.source)} → ${esc(p.data.target)}<br>${esc(d.value)}: <strong>${esc(fmtNum(p.data.value))}</strong>`
        : `<strong>${esc(p.name)}</strong><br>${esc(fmtNum(p.value))}` },
    graphic: dropped ? [{ type: "text", left: 0, bottom: 0,
      style: { text: `${dropped} transition${dropped > 1 ? "s" : ""} back to an earlier state left out`, fill: cssVar("--muted"), fontSize: 11 } }] : [],
    series: [{
      type: "sankey", left: 8, right: 110, top: 8, bottom: dropped ? 24 : 8,
      nodeWidth: 14, nodeGap: 12, draggable: false, layoutIterations: 64,
      data: names.map((n) => ({ name: n, itemStyle: { color: colors.color(n), borderWidth: 0 } })),
      links,
      lineStyle: { color: "gradient", opacity: isDark() ? 0.45 : 0.35, curveness: 0.5 },
      label: { color: cssVar("--text"), fontSize: 12, textBorderColor: cssVar("--panel"), textBorderWidth: 3 },
      labelLayout: { hideOverlap: true }, // narrow panels; the tooltip names them
      emphasis: { focus: "adjacency", lineStyle: { opacity: 0.7 } },
    }],
  };
}

// quantile of sorted numbers, linear between neighbours
function quantile(s: number[], q: number) {
  const pos = (s.length - 1) * q, lo = Math.floor(pos);
  return lo + 1 < s.length ? s[lo] + (s[lo + 1] - s[lo]) * (pos - lo) : s[lo];
}

// --- boxplot: per x value the spread of y: box from the 25th to the 75th
// percentile, line at the median, whiskers to the farthest values within
// 1.5 box lengths; values beyond are dots.

function boxplotOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]);
  const groups = new Map<string, number[]>();
  for (const r of d.rows) {
    const k = key(r[xi]), v = toNum(r[yi]);
    if (!groups.has(k)) groups.set(k, []);
    if (v != null) groups.get(k)!.push(v);
  }
  const cats = [...groups.keys()];
  const stats: number[][] = [], outliers: number[][] = [];
  cats.forEach((k, i) => {
    const s = groups.get(k)!.sort((a, b) => a - b);
    if (!s.length) { stats.push([]); return; }
    const q1 = quantile(s, 0.25), med = quantile(s, 0.5), q3 = quantile(s, 0.75), iqr = q3 - q1;
    const lo = s.find((v) => v >= q1 - 1.5 * iqr)!, hi = s.findLast((v) => v <= q3 + 1.5 * iqr)!;
    stats.push([lo, q1, med, q3, hi, s.length]);
    for (const v of s) if (v < lo || v > hi) outliers.push([i, v]);
  });
  const c = PALETTE[mode()][0];
  const f = (v: number) => esc(fmtNum(v));
  return {
    ...b,
    grid: grid(b, true, []), // room for the name of the y axis
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => {
        if (p.seriesType === "scatter") return `${esc(d.x)} ${esc(labels(cats)[p.value[0]])}<br>${esc(d.y[0])}: <strong>${f(p.value[1])}</strong> (outlier)`;
        const [lo, q1, med, q3, hi, n] = stats[p.dataIndex];
        return `<strong>${esc(labels(cats)[p.dataIndex])}</strong> · ${n} values<br>` +
          `median <strong>${f(med)}</strong><br>middle half ${f(q1)} – ${f(q3)}<br>${muted(`whiskers ${f(lo)} – ${f(hi)}`)}`;
      } },
    xAxis: axis(b, { type: "category", data: labels(cats), splitLine: { show: false } }),
    yAxis: axis(b, { type: "value", scale: true, name: d.y[0], nameTextStyle: { color: cssVar("--muted"), align: "left" } }),
    series: [
      { type: "boxplot", data: stats.map((s) => s.slice(0, 5)), boxWidth: [8, 48],
        itemStyle: { color: c + "33", borderColor: c, borderWidth: 1.5 },
        emphasis: { itemStyle: { borderWidth: 2 } } },
      { type: "scatter", data: outliers, symbolSize: 6,
        itemStyle: { color: PALETTE[mode()][1], opacity: 0.8 } },
    ],
  };
}

// niceStep rounds a bin width up to 1, 2, 2.5 or 5 times a power of ten.
function niceStep(raw: number) {
  const p = 10 ** Math.floor(Math.log10(raw)), f = raw / p;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 2.5 ? 2.5 : f <= 5 ? 5 : 10) * p;
}

// --- histogram: how many rows fall in each range of x; with colour, the
// counts stack per colour value.

function histogramOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), ci = d.color ? col(d, d.color) : -1;
  const vals = d.rows.map((r) => ({ v: toNum(r[xi]), g: ci >= 0 ? key(r[ci]) : "all" })).filter((e): e is { v: number; g: string } => e.v != null && Number.isFinite(e.v));
  const xs = vals.map((e) => e.v);
  const min = Math.min(...xs), max = Math.max(...xs);
  const n = Math.min(30, Math.max(5, Math.ceil(Math.sqrt(xs.length))));
  const step = max > min ? niceStep((max - min) / n) : 1;
  const start = Math.floor(min / step) * step;
  const bins = Math.min(200, Math.floor((max - start) / step) + 1);
  const edge = (i: number) => +(start + i * step).toFixed(10);
  const colors = ci >= 0 ? colorMap(vals.map((e) => e.g)) : null;
  const groups = colors ? colors.order : ["all"];
  const counts = new Map(groups.map((g) => [g, new Array<number>(bins).fill(0)]));
  for (const e of vals) counts.get(e.g)![Math.min(bins - 1, Math.floor((e.v - start) / step))]++;
  const cats = Array.from({ length: bins }, (_, i) => `${edge(i)}–${edge(i + 1)}`);
  return {
    ...b,
    grid: { ...grid(b, !!colors, []), bottom: 28 },
    legend: { ...b.legend, show: !!colors },
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "shadow" },
      formatter: (ps: any[]) => `${esc(d.x)} ${esc(cats[ps[0].dataIndex])}<br>` +
        ps.map((p) => `${p.marker}${esc(colors ? p.seriesName : "rows")}: <strong>${p.value}</strong>`).join("<br>") },
    xAxis: axis(b, { type: "category", data: cats.map((_, i) => String(edge(i))), name: d.x,
      nameLocation: "middle", nameGap: 26, nameTextStyle: { color: cssVar("--muted") },
      splitLine: { show: false }, axisLabel: { ...b.axis.axisLabel, interval: "auto" } }),
    yAxis: axis(b, { type: "value", minInterval: 1 }),
    series: groups.map((g) => ({
      name: colors ? `${d.color} ${g}` : "rows", type: "bar", stack: "n", data: counts.get(g),
      barCategoryGap: "4%", itemStyle: { color: colors ? colors.color(g) : PALETTE[mode()][0],
        borderColor: cssVar("--panel"), borderWidth: colors ? 1 : 0 },
      emphasis: { focus: "series" },
    })),
  };
}

// --- calendar: one cell per day, shaded by value; weeks run left to
// right, Monday on top. At most the last year of the data is shown.

const DAY = 86400000;

function calendarSpan(d: ChartData) {
  const xi = col(d, d.x);
  const ts = d.rows.map((r) => toTime(r[xi])).filter((t) => t != null) as number[];
  if (!ts.length) return null;
  // at least twelve weeks, so a few days still read as a calendar
  const last = Math.max(...ts), first = Math.min(Math.max(Math.min(...ts), last - 365 * DAY), last - 83 * DAY);
  const monday = (t: number) => { const x = new Date(t); return t - ((x.getDay() + 6) % 7) * DAY; };
  return { first, last, weeks: Math.round((monday(last) - monday(first)) / (7 * DAY)) + 1 };
}

function calendarCell(d: ChartData, width: number) {
  const span = calendarSpan(d);
  return span ? Math.max(10, Math.min(26, Math.floor((width - 56) / span.weeks))) : 16;
}

function calendarOption(d: ChartData, width: number) {
  const b = base();
  const xi = col(d, d.x), vi = col(d, d.value);
  const span = calendarSpan(d)!;
  const sums = new Map<string, number>();
  for (const r of d.rows) {
    const t = toTime(r[xi]), v = toNum(r[vi]);
    if (t == null || t < span.first - DAY || v == null) continue;
    const k = dayKey(t);
    sums.set(k, (sums.get(k) ?? 0) + v);
  }
  const vals = [...sums.values()];
  const lo = Math.min(0, ...vals), hi = Math.max(1, ...vals);
  const cs = calendarCell(d, width);
  return {
    ...b,
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => `${esc(new Date(p.value[0]).toDateString())}<br>${esc(d.value)}: <strong>${esc(fmtNum(p.value[1]))}</strong>` },
    visualMap: {
      type: "continuous", min: lo, max: hi, calculable: false,
      orient: "horizontal", left: 0, bottom: 0, itemHeight: 160, itemWidth: 10,
      text: [String(hi), String(lo)], textGap: 8, textStyle: { color: cssVar("--muted"), fontSize: 11 },
      inRange: { color: RAMP[mode()] },
    },
    calendar: {
      range: [dayKey(span.first), dayKey(span.last)], left: 36, top: 24, cellSize: [cs, cs],
      orient: "horizontal",
      // days without a row: a faint cell
      itemStyle: { color: cssVar("--line"), opacity: 0.5, borderColor: cssVar("--panel"), borderWidth: 2, borderRadius: 3 },
      splitLine: { show: false },
      dayLabel: { firstDay: 1, nameMap: ["S", "M", "T", "W", "T", "F", "S"], color: cssVar("--muted"), fontSize: 10 },
      monthLabel: { color: cssVar("--muted"), fontSize: 11 },
      yearLabel: { show: false },
    },
    series: [{
      type: "heatmap", coordinateSystem: "calendar",
      data: [...sums].map(([k, v]) => [k, v]),
      itemStyle: { borderColor: cssVar("--panel"), borderWidth: 2, borderRadius: 3 },
      emphasis: { itemStyle: { borderColor: cssVar("--text"), borderWidth: 1 } },
    }],
  };
}

// --- treemap: a box per x value, as large as y; with colour, the boxes of
// one value sit together in its colour.

// ink is the text colour that reads better on a box of colour hex.
function ink(hex: string) {
  const [r, g, b] = [1, 3, 5].map((i) => { const c = parseInt(hex.slice(i, i + 2), 16) / 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.179 ? "#1d1d1b" : "#ffffff";
}

function treemapOption(d: ChartData) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), ci = d.color ? col(d, d.color) : -1;
  const colors = ci >= 0 ? colorMap(d.rows.map((r) => r[ci])) : null;
  const groups = new Map<string, Map<string, { value: number; row: number }>>();
  d.rows.forEach((r, i) => {
    const v = toNum(r[yi]), g = ci >= 0 ? key(r[ci]) : "";
    if (v == null || !(v > 0)) return;
    if (!groups.has(g)) groups.set(g, new Map());
    const boxes = groups.get(g)!, k = key(r[xi]);
    boxes.set(k, { value: (boxes.get(k)?.value ?? 0) + v, row: boxes.get(k)?.row ?? i });
  });
  const total = [...groups.values()].flatMap((m) => [...m.values()]).reduce((a, x) => a + x.value, 0);
  const boxes = (g: string) => {
    const color = colors ? colors.color(g) : PALETTE[mode()][0];
    return [...groups.get(g)!].map(([name, x]) => ({ name, value: x.value, row: x.row, group: g, itemStyle: { color }, label: { color: ink(color) } }));
  };
  const panel = cssVar("--panel");
  return {
    ...b,
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => (p.name ? `${p.data?.group ? muted(esc(p.data.group)) + "<br>" : ""}<strong>${esc(p.name)}</strong><br>${esc(d.y[0])}: ${esc(fmtNum(p.value))}` +
        ` · ${total ? Math.round((p.value / total) * 100) : 0}%${d.links?.[p.data?.row] ? "<br>" + muted("click to open") : ""}` : "") },
    series: [{
      type: "treemap", left: 0, right: 0, top: 0, bottom: 0, roam: false, nodeClick: false, breadcrumb: { show: false },
      cursor: d.links ? "pointer" : "default",
      data: colors ? colors.order.filter((g) => groups.has(g)).map((g) => ({ name: g, children: boxes(g) })) : groups.has("") ? boxes("") : [],
      label: { fontSize: 12, lineHeight: 16, formatter: (p: any) => `${p.name}\n${fmtNum(p.value)}`, overflow: "truncate" },
      upperLabel: { show: false },
      levels: [
        { itemStyle: { gapWidth: colors ? 6 : 2, borderWidth: 0, borderColor: panel } },
        colors
          ? { itemStyle: { gapWidth: 2, borderWidth: 0, borderColor: panel }, upperLabel: { show: true, height: 22, color: cssVar("--text"), fontSize: 12, fontWeight: 600 } }
          : { itemStyle: { borderColor: panel } },
      ],
    }],
  };
}

// --- gauge: one number on a scale from 0 to the value column, or to 100;
// marks are ticks and bands along the outside.

function gaugeOption(d: ChartData) {
  const b = base();
  const row = d.rows[0], v = toNum(row[col(d, d.y[0])]);
  const end = (d.value && toNum(row[col(d, d.value)])) || 100;
  const arc = { type: "gauge", min: 0, max: end, startAngle: 210, endAngle: -30, center: ["50%", 130], splitLine: { show: false }, axisTick: { show: false } };
  const at = (x: number) => Math.min(1, Math.max(0, x / end));
  const marks = placedMarks(d);
  // where the outer ring changes: clear, but for the marks
  const spans = marks.map((m) => (m.to == null ? [at(m.from) - 0.007, at(m.from) + 0.007] : [at(m.from), at(m.to)]));
  const edges = [...new Set([...spans.flat().map((x) => Math.min(1, Math.max(0, x))), 1])].sort((a, b) => a - b);
  const ring = edges.map((e, i) => {
    const mid = (e + (edges[i - 1] ?? 0)) / 2, hit = spans.findIndex(([a, z]) => mid >= a && mid <= z);
    return [e, hit < 0 ? "transparent" : marks[hit].to == null ? cssVar("--text") : cssVar("--muted")];
  });
  const notes = marks.map((m) => `${m.label ? m.label + " " : ""}${fmtNum(m.from)}${m.to == null ? "" : "–" + fmtNum(m.to)}`).join(" · ");
  return {
    ...b,
    tooltip: { show: false },
    title: { text: notes, left: "center", bottom: 0, textStyle: { color: cssVar("--muted"), fontSize: 12, fontWeight: 400 } },
    series: [
      { ...arc, radius: 104, pointer: { show: false }, splitNumber: 1,
        progress: { show: v != null, width: 16, itemStyle: { color: PALETTE[mode()][0] } },
        axisLine: { lineStyle: { width: 16, color: [[1, cssVar("--line")]] } },
        axisLabel: { distance: 12, color: cssVar("--muted"), fontSize: 11, formatter: (x: number) => fmtNum(x) },
        title: { show: true, offsetCenter: [0, 22], color: cssVar("--muted"), fontSize: 11 },
        detail: { offsetCenter: [0, -8], color: cssVar("--text"), fontSize: 28, fontWeight: 600, formatter: () => fmtNum(v) },
        data: [{ value: v ?? 0, name: d.y[0] }] },
      ...(marks.length ? [{ ...arc, radius: 115, silent: true, pointer: { show: false }, progress: { show: false },
        axisLine: { lineStyle: { width: 10, color: ring } }, axisLabel: { show: false }, detail: { show: false }, data: [] }] : []),
    ],
  };
}

// --- graph: what connects to what, as nodes and arrows; unlike a sankey it
// can show ways back. Without value, each row counts once.

function graphOption(d: ChartData, width: number) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), vi = d.value ? col(d, d.value) : -1;
  const sums = new Map<string, { source: string; target: string; value: number }>();
  const weight = new Map<string, number>();
  for (const r of d.rows) {
    const source = key(r[xi]), target = key(r[yi]), v = vi >= 0 ? toNum(r[vi]) : 1;
    if (v == null || !(v > 0)) continue;
    const k = JSON.stringify([source, target]), e = sums.get(k) ?? { source, target, value: 0 };
    e.value += v;
    sums.set(k, e);
    for (const n of new Set([source, target])) weight.set(n, (weight.get(n) ?? 0) + v);
  }
  const edges = [...sums.values()], names = [...weight.keys()], colors = colorMap(names);
  const most = Math.max(1, ...weight.values()), widest = Math.max(1, ...edges.map((e) => e.value));
  const spots = spread(names, edges, Math.max(100, width - 120), chartHeight(d, width) - 74);
  const what = esc(d.value || "rows");
  return {
    ...b,
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p: any) => p.dataType === "edge"
        ? `${esc(p.data.source)} → ${esc(p.data.target)}<br>${what}: <strong>${esc(fmtNum(p.data.value))}</strong>`
        : `<strong>${esc(p.name)}</strong><br>${what} in and out: ${esc(fmtNum(p.value))}` },
    series: [{
      type: "graph", layout: "none", left: 60, right: 60, top: 30, bottom: 44, roam: false,
      data: names.map((n, i) => ({ id: n, name: n, x: spots[i][0], y: spots[i][1], value: weight.get(n), symbolSize: 14 + 30 * Math.sqrt(weight.get(n)! / most),
        itemStyle: { color: colors.color(n), borderColor: cssVar("--panel"), borderWidth: 2 } })),
      links: edges.map((e) => ({ ...e, lineStyle: { width: 1 + 6 * Math.sqrt(e.value / widest) } })),
      edgeSymbol: ["none", "arrow"], edgeSymbolSize: [0, 9],
      lineStyle: { color: "source", opacity: 0.5, curveness: 0.18 },
      label: { show: true, position: "bottom", color: cssVar("--text"), fontSize: 12, textBorderColor: cssVar("--panel"), textBorderWidth: 3 },
      labelLayout: { hideOverlap: true },
      emphasis: { focus: "adjacency", lineStyle: { opacity: 0.9 } },
    }],
  };
}

// --- candlestick: per x the first, highest, lowest and last value. Blue
// rose, orange fell: whether up is good depends on the number.

function candlestickOption(d: ChartData) {
  const b = base();
  const cats = xAxisOf(d).values, shown = labels(cats);
  const [open, high, low, close] = d.y.map((name) => col(d, name));
  const up = PALETTE[mode()][0], down = PALETTE[mode()][1];
  const z = zoom(cats.length);
  return {
    ...b,
    grid: grid(b, false, z),
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "line" },
      formatter: (ps: any[]) => {
        const r = d.rows[ps[0].dataIndex];
        return `<strong>${esc(shown[ps[0].dataIndex])}</strong><br>` + d.y.map((name) => `${esc(name)}: <strong>${esc(r[col(d, name)] ?? "–")}</strong>`).join("<br>");
      } },
    xAxis: axis(b, { type: "category", data: shown, splitLine: { show: false } }),
    yAxis: axis(b, { type: "value", scale: true }),
    dataZoom: z,
    series: [{
      type: "candlestick", barMaxWidth: 24,
      data: d.rows.map((r) => { const v = [open, close, low, high].map((i) => toNum(r[i])); return v.includes(null) ? "-" : v; }),
      itemStyle: { color: up, borderColor: up, color0: down, borderColor0: down },
    }],
  };
}

// --- marks: lines and bands at fixed values, and the picked time range

function markSeries(d: ChartData, marks: Placed[]) {
  const category = xAxisOf(d).kind === "category";
  const text = cssVar("--text"), accent = cssVar("--accent"), panel = cssVar("--panel");
  const draw = (of: Placed[], front: boolean) => (params: any, api: any) => {
    const m = of[params.dataIndex], cs = params.coordSys, right = cs.x + cs.width, bottom = cs.y + cs.height;
    const color = m.picked ? accent : text;
    const pos = (v: number): number => (m.axis === "x" ? api.coord([v, 0])[0] : api.coord([0, v])[1]);
    const words = (x: number, y: number, align: string, verticalAlign: string) => ({ type: "text",
      style: { x, y, text: m.label, align, verticalAlign, fill: color, fontSize: 11, stroke: panel, lineWidth: 3 } });
    // a band goes behind the data, its label in front
    const parts = (shape: unknown, label: unknown) => ({ type: "group", children: m.to == null ? [shape, label] : [front ? label : shape] });
    let a = pos(m.from), z = m.to == null ? a : pos(m.to);
    if (m.axis === "x" && m.to != null && category && d.type !== "line") { // whole buckets
      const half = api.size([1, 0])[0] / 2;
      a -= half;
      z += half;
    }
    if (m.axis === "x") {
      if (z < cs.x || a > right) return null;
      a = Math.max(a, cs.x);
      z = Math.min(z, right);
      const label = a > right - 80 ? words(z - 4, cs.y + 2, "right", "top") : words(a + 4, cs.y + 2, "left", "top");
      return parts(m.to == null
        ? { type: "line", shape: { x1: a, y1: cs.y, x2: a, y2: bottom }, style: { stroke: color, lineWidth: 1.5, lineDash: [5, 4] } }
        : { type: "rect", shape: { x: a, y: cs.y, width: Math.max(z - a, 1), height: cs.height }, style: { fill: color, opacity: 0.1 } }, label);
    }
    const top = Math.max(Math.min(a, z), cs.y), low = Math.min(Math.max(a, z), bottom);
    if (low < cs.y || top > bottom) return null;
    return m.to == null
      ? parts({ type: "line", shape: { x1: cs.x, y1: a, x2: right, y2: a }, style: { stroke: color, lineWidth: 1.5, lineDash: [5, 4] } },
        a - cs.y < 16 ? words(right - 4, a + 3, "right", "top") : words(right - 4, a - 3, "right", "bottom"))
      : parts({ type: "rect", shape: { x: cs.x, y: top, width: cs.width, height: Math.max(low - top, 1) }, style: { fill: color, opacity: 0.1 } },
        words(right - 4, top + 2, "right", "top"));
  };
  // marks do not count as data: no axis is stretched, nothing is in the tooltip
  return [marks.filter((m) => m.to != null), marks].flatMap((of, i) => (of.length ? [{
    type: "custom", silent: true, clip: true, z: i ? 5 : 1, tooltip: { show: false }, encode: { x: -1, y: -1 }, animation: false,
    renderItem: draw(of, i === 1), data: of.map(() => [0]),
  }] : []));
}

/** Adds the marks, makes room for those beyond the values, and sets up picking a range. */
function finish(d: ChartData, option: any) {
  const marks = d.type === "gauge" ? [] : placedMarks(d);
  if (marks.length && option.xAxis) {
    option.series = [...option.series, ...markSeries(d, marks)];
    const ys = marks.filter((m) => m.axis === "y").flatMap((m) => [m.from, m.to ?? m.from]);
    if (ys.length) {
      const lo = Math.min(...ys), hi = Math.max(...ys);
      const nice = (v: number, span: number, round: (x: number) => number) => { const s = niceStep((span || Math.abs(v) || 1) / 5); return +(round(v / s) * s).toFixed(10); };
      option.yAxis.max = (v: any) => (hi > v.max ? nice(hi, hi - Math.min(v.min, lo), Math.ceil) : null);
      option.yAxis.min = (v: any) => (lo < v.min && (lo < 0 || option.yAxis.scale) ? nice(lo, Math.max(v.max, hi) - lo, Math.floor) : null);
    }
  }
  if (d.pickable && canPick(d)) {
    const color = cssVar("--accent");
    option.toolbox = { show: false };
    option.brush = { toolbox: [], xAxisIndex: 0, brushMode: "single", transformable: false, throttleType: "debounce", throttleDelay: 100,
      brushStyle: { color, opacity: 0.18, borderColor: color, borderWidth: 1 }, outOfBrush: { colorAlpha: 1 }, inBrush: { colorAlpha: 1 } };
    // dragging picks; zooming is left to the wheel and the slider
    option.dataZoom = (option.dataZoom ?? []).map((z: any) => (z.type === "inside" ? { ...z, moveOnMouseMove: false } : z));
  }
  return option;
}

// --- what the component uses

const BUILD: Record<string, (d: ChartData, width: number) => Record<string, unknown>> = { bar: barOption, line: lineOption, timeline: timelineOption, scatter: scatterOption, heatmap: heatmapOption,
  pie: pieOption, sankey: sankeyOption, boxplot: boxplotOption, histogram: histogramOption, calendar: calendarOption,
  treemap: treemapOption, gauge: gaugeOption, graph: graphOption, candlestick: candlestickOption };

export const chartOption = (d: ChartData, width: number): Record<string, unknown> => finish(d, BUILD[d.type](d, width));

export function chartHeight(d: ChartData, width: number) {
  const distinct = (name: string | undefined) => new Set(d.rows.map((r) => r[col(d, name)])).size;
  if (d.type === "calendar") return 24 + 7 * calendarCell(d, width) + 48;
  if (d.type === "gauge") return d.marks?.length ? 236 : 210;
  if (d.type === "treemap") return 340;
  if (d.type === "graph") return Math.max(340, Math.min(640, 200 + new Set([...d.rows.map((r) => r[col(d, d.x)]), ...d.rows.map((r) => r[col(d, d.y[0])])]).size * 24));
  if (d.type === "pie") return 300 + Math.ceil(distinct(d.x) / 3) * 22;
  if (d.type === "sankey") return Math.max(280, Math.min(640, (distinct(d.x) + distinct(d.y[0])) * 22));
  if (d.type === "timeline") return Math.max(160, 56 + distinct(d.y[0]) * 36 + (d.rows.length > 60 ? 32 : 0));
  if (d.type === "heatmap") return Math.max(180, 80 + distinct(d.y[0]) * 28);
  return 320;
}
