// Draws the charts with ECharts from the result rows the page embeds in
// data-chart. The table under each chart holds the same rows.
"use strict";

// Categorical palette in fixed slot order, light and dark steps. The first
// eight were picked by hand; the other 24 were computed to sit as far as
// possible from those and from each other (OKLab distance). Not checked for
// colour blindness: legend and tooltip name every value.
// Colour follows the value, not its rank: a hash of the value picks the slot
// (see colorMap), and anything past 32 shares the neutral "other" grey.
const PALETTE = {
  light: [
    "#257de0", "#f47230", "#00b894", "#f2a600", "#ee7fac", "#008a17", "#6a4ce2", "#ec4647",
    "#75061c", "#ec27fa", "#0f4064", "#a7016d", "#ad6723", "#1b490f", "#2f03fb", "#9b7be9",
    "#1d6c5b", "#16b3eb", "#6dcd09", "#ba0d01", "#69126f", "#989912", "#aa678e", "#e5259a",
    "#548a97", "#ae29c9", "#685282", "#3d0d9e", "#b0aff5", "#e781fe", "#084fba", "#6e4a1a",
  ],
  dark: [
    "#338ced", "#e76624", "#00a888", "#d28e05", "#e24d8b", "#0aac23", "#9887ef", "#eb6263",
    "#f7a792", "#fec0f7", "#1988a3", "#af2055", "#dfdb9d", "#65fe3a", "#133eff", "#7e0ef3",
    "#157123", "#82eafc", "#a2b289", "#ac5107", "#ba00a4", "#b0cd26", "#fc09df", "#a77e95",
    "#2bdda4", "#bc48fe", "#8b57be", "#2a5aab", "#afb4de", "#f584fd", "#02bced", "#85861f",
  ],
};
const OTHER = { light: "#a3a39c", dark: "#6b6b66" };
// Sequential blue ramp for heatmaps, low to high. On dark the low end sits
// near the surface and the high end is light.
const RAMP = {
  light: ["#e6f0fc", "#9dc8f7", "#519ced", "#2370cd", "#0e3d7e"],
  dark: ["#1b2735", "#1757ac", "#2370cd", "#519ced", "#b6d5f8"],
};

// The theme switch sets data-theme on <html>; without it the OS decides.
function dark() {
  const t = document.documentElement.dataset.theme;
  if (t === "dark") return true;
  if (t === "light") return false;
  return matchMedia("(prefers-color-scheme: dark)").matches;
}
const mode = () => (dark() ? "dark" : "light");
const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

// --- values

const TIME_RE = /^(\d{4}-\d{2}-\d{2})(?:[ T](\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?))?(?: ?([+-]\d{2}:\d{2}|Z))?$/;

// toTime parses the server's time format ("2006-01-02 15:04:05[.ffffff][ +02:00]").
// Without a zone the wall clock is kept as the browser's local time.
function toTime(s) {
  if (s == null) return null;
  const m = TIME_RE.exec(s);
  if (!m) return null;
  const t = Date.parse(`${m[1]}T${m[2] || "00:00:00"}${m[3] || ""}`);
  return Number.isNaN(t) ? null : t;
}

const toNum = (s) => (s == null || s === "" ? null : Number(s));
const key = (v) => (v == null ? "NULL" : v);

function compareValues(a, b) {
  const x = Number(a), y = Number(b);
  if (!Number.isNaN(x) && !Number.isNaN(y)) return x - y;
  return String(a).localeCompare(String(b), undefined, { numeric: true });
}

// allTimes reports whether every non-NULL value is a time.
function allTimes(values) {
  let any = false;
  for (const v of values) {
    if (v == null || v === "NULL") continue;
    if (toTime(v) == null) return false;
    any = true;
  }
  return any;
}

// hash is FNV-1a with a final mix, so that short, similar values (100, 200,
// 300) also differ in the low bits that pick the slot.
function hash(s) {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 0x01000193);
  h = Math.imul(h ^ (h >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return (h ^ (h >>> 16)) >>> 0;
}

// colorMap gives each value the slot its hash picks, so a value keeps its
// colour when others come and go. When two values want the same slot, the
// first in sort order gets it; the rest take the next free slots, after every
// value without a clash has its own.
function colorMap(values) {
  const pal = PALETTE[mode()];
  const order = [...new Set(values.map(key))].sort(compareValues);
  const slots = new Array(pal.length).fill(null);
  const clashed = [];
  for (const v of order) {
    const i = hash(String(v)) % pal.length;
    if (slots[i] == null) slots[i] = v;
    else clashed.push(v);
  }
  for (const v of clashed) {
    const want = hash(String(v)) % pal.length;
    const step = slots.findIndex((_, k) => slots[(want + k) % pal.length] == null);
    if (step < 0) break; // all taken: the rest are grey
    slots[(want + step) % pal.length] = v;
  }
  const m = new Map(order.map((v) => [v, OTHER[mode()]]));
  slots.forEach((v, i) => { if (v != null) m.set(v, pal[i]); });
  return { order, color: (v) => m.get(key(v)) };
}

const p2 = (n) => String(n).padStart(2, "0");

function fmtTime(t) {
  if (t == null) return "–";
  const d = new Date(t);
  return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`;
}

// labels formats categories: times compactly (dates only when every value
// is at midnight, else month-day and time), anything else as it is.
function labels(values) {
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

function fmtDuration(ms) {
  if (ms == null || ms < 0) return "";
  let s = Math.round(ms / 1000);
  const parts = [];
  for (const [unit, n] of [["d", 86400], ["h", 3600], ["m", 60]]) {
    if (s >= n) { parts.push(Math.floor(s / n) + unit); s %= n; }
  }
  if (s || !parts.length) parts.push(s + "s");
  return parts.slice(0, 2).join(" ");
}

const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const muted = (s) => `<span style="color:${cssVar("--muted")}">${s}</span>`;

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
function axis(b, extra) {
  const out = { ...b.axis, ...extra };
  for (const k of ["axisLine", "axisLabel", "splitLine"]) out[k] = { ...b.axis[k], ...(extra[k] || {}) };
  return out;
}

function zoom(points) {
  return points > 60 ? [{ type: "inside" }, { type: "slider", height: 18, bottom: 4 }] : [];
}

function grid(b, legend, z) {
  return { ...b.grid, top: legend ? 36 : 16, bottom: z.length ? 32 : 8 };
}

const col = (d, name) => d.columns.indexOf(name);

// pivot turns long rows (x, color, y) into one series per colour value over
// the distinct x values, summing duplicates.
function pivot(d) {
  const xi = col(d, d.x), yi = col(d, d.y[0]), ci = col(d, d.color);
  const xs = [];
  const seen = new Map();
  for (const r of d.rows) {
    const x = key(r[xi]);
    if (!seen.has(x)) { seen.set(x, xs.length); xs.push(x); }
  }
  const colors = colorMap(d.rows.map((r) => r[ci]));
  const groups = new Map(colors.order.map((g) => [g, new Array(xs.length).fill(null)]));
  for (const r of d.rows) {
    const arr = groups.get(key(r[ci])), i = seen.get(key(r[xi])), v = toNum(r[yi]);
    if (v != null) arr[i] = (arr[i] ?? 0) + v;
  }
  return { xs, colors, groups };
}

// --- bar: x as categories; one series per y column, or stacked per colour

function barOption(d) {
  const b = base();
  const pal = PALETTE[mode()];
  const xi = col(d, d.x);
  let cats, series, legend;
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
      label: { show: d.rows.length <= 12 && d.y.length === 1, position: "top", color: cssVar("--muted"), fontSize: 11 },
      emphasis: { focus: "series" },
    }));
  }
  const z = zoom(cats.length);
  return {
    ...b,
    grid: grid(b, legend, z),
    legend: { ...b.legend, show: legend },
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "shadow" },
      valueFormatter: (v) => (v == null ? "–" : v) },
    xAxis: axis(b, { type: "category", data: labels(cats), splitLine: { show: false } }),
    yAxis: axis(b, { type: "value" }),
    dataZoom: z,
    series,
  };
}

// --- line: time axis when x holds times, else categories; one line per y
// column, or per colour value

function lineOption(d) {
  const b = base();
  const pal = PALETTE[mode()];
  const xi = col(d, d.x);
  const isTime = allTimes(d.rows.map((r) => r[xi]));
  const many = d.rows.length > 40;
  const style = (color) => ({
    type: "line", showSymbol: !many, symbolSize: 8, connectNulls: false,
    lineStyle: { width: 2 }, itemStyle: { color }, emphasis: { focus: "series" },
  });
  let series, cats, legend;
  if (d.color) {
    const pv = pivot(d);
    legend = true;
    cats = pv.xs;
    series = pv.colors.order.map((g) => ({
      ...style(pv.colors.color(g)), name: `${d.color} ${g}`,
      data: pv.groups.get(g).map((v, i) => (isTime ? [toTime(pv.xs[i]), v] : v)),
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
      valueFormatter: (v) => (v == null ? "–" : v) },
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

function scatterOption(d) {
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
      formatter: (p) => {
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

function heatmapOption(d) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), vi = col(d, d.value);
  const xs = [...new Set(d.rows.map((r) => key(r[xi])))].sort(compareValues);
  const ys = [...new Set(d.rows.map((r) => key(r[yi])))].sort(compareValues);
  const cells = d.rows.map((r) => [xs.indexOf(key(r[xi])), ys.indexOf(key(r[yi])), toNum(r[vi])]);
  const vals = cells.map((v) => v[2]).filter((v) => v != null);
  const lo = Math.min(0, ...vals), hi = Math.max(1, ...vals);
  // cell text: light on the strong end of the ramp, dark on the weak end
  // (the ramp runs dark-to-light in dark mode, so the ends swap)
  const strong = (v) => v != null && (v - lo) / (hi - lo) > 0.55;
  const ink = (v) => (strong(v) === !dark() ? "#ffffff" : "#1d1d1b");
  const data = cells.map((c) => ({ value: c, label: { color: ink(c[2]) } }));
  const xl = labels(xs), yl = labels(ys);
  return {
    ...b,
    grid: { ...b.grid, top: 8, bottom: 44 },
    tooltip: {
      ...b.tooltip, trigger: "item",
      formatter: (p) => `${esc(d.y[0])} ${esc(yl[p.value[1]])} · ${esc(d.x)} ${esc(xl[p.value[0]])}<br>` +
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
        formatter: (p) => (p.value[2] == null || p.value[2] === 0 ? "" : p.value[2]) },
      emphasis: { itemStyle: { borderColor: cssVar("--text"), borderWidth: 1 } },
    }],
  };
}

// --- timeline: one lane per y value, a bar per row from x to x_end (or to
// the next row's x); the last row without an end is a diamond.

function timelineOption(d) {
  const b = base();
  const xi = col(d, d.x), ei = d.x_end ? col(d, d.x_end) : -1;
  const yi = col(d, d.y[0]), ci = d.color ? col(d, d.color) : -1;

  const rows = d.rows
    .map((r, i) => ({ r, i, start: toTime(r[xi]) }))
    .filter((e) => e.start != null)
    .sort((a, b) => a.start - b.start);
  rows.forEach((e, i) => {
    e.end = ei >= 0 ? toTime(e.r[ei]) : i + 1 < rows.length ? rows[i + 1].start : null;
  });

  const lanes = [];
  for (const e of rows) {
    const lane = key(e.r[yi]);
    if (!lanes.includes(lane)) lanes.push(lane);
    e.lane = lanes.indexOf(lane);
  }
  const colors = ci >= 0 ? colorMap(rows.map((e) => e.r[ci])) : null;
  const groups = colors ? colors.order : ["all"];

  const renderItem = (params, api) => {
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
    const rect = echarts.graphic.clipRectByRect(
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
      formatter: (p) => {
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
      min: (v) => v.min - Math.max((v.max - v.min) * 0.03, 30000),
      max: (v) => v.max + Math.max((v.max - v.min) * 0.03, 30000) }),
    // long lane names (order numbers) are cut in the middle: they differ
    // at the end; the tooltip has them in full
    yAxis: axis(b, { type: "category", data: lanes, inverse: true, splitLine: { show: false },
      axisLabel: { formatter: (v) => (v.length > 14 ? v.slice(0, 3) + "…" + v.slice(-8) : v) } }),
    dataZoom: z.map((x) => ({ ...x, filterMode: "weakFilter" })),
    series,
  };
}

// --- pie: share per x value as a donut, total in the middle. Slices keep
// the colour of their value; past 32 they share the grey.

function pieOption(d) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]);
  const sums = new Map(), first = new Map();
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
      formatter: (p) => `${esc(d.x)} <strong>${esc(p.name)}</strong><br>${esc(d.y[0])}: ${esc(fmtNum(p.value))} · ${p.percent}%` +
        (d.links?.[p.data.row] ? "<br>" + muted("click to open") : "") },
    // names and shares sit in the legend below: outside labels do not fit
    // a narrow panel
    legend: { ...b.legend, top: "auto", bottom: 0, left: "center", itemGap: 12,
      formatter: (name) => { const v = data.find((x) => x.name === name)?.value ?? 0;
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

const fmtNum = (v) => (v == null ? "–" : Number.isInteger(v) ? String(v) : String(+v.toFixed(2)));

// --- sankey: flows from x to y, as wide as value. ECharts needs a graph
// without cycles: the weakest transitions that lead back to an earlier
// state are left out, and the chart says how many.

function sankeyOption(d) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]), vi = col(d, d.value);
  const sums = new Map();
  for (const r of d.rows) {
    const from = String(key(r[xi])), to = String(key(r[yi])), v = toNum(r[vi]);
    if (v == null || v <= 0) continue;
    const k = JSON.stringify([from, to]);
    sums.set(k, (sums.get(k) ?? 0) + v);
  }
  const edges = [...sums].map(([k, value]) => { const [source, target] = JSON.parse(k); return { source, target, value }; })
    .sort((a, b) => b.value - a.value);
  const out = new Map(), links = [];
  const reaches = (from, to, seen = new Set()) => {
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
      formatter: (p) => p.dataType === "edge"
        ? `${esc(p.data.source)} → ${esc(p.data.target)}<br>${esc(d.value)}: <strong>${esc(fmtNum(p.data.value))}</strong>`
        : `<strong>${esc(p.name)}</strong><br>${esc(fmtNum(p.value))}` },
    graphic: dropped ? [{ type: "text", left: 0, bottom: 0,
      style: { text: `${dropped} transition${dropped > 1 ? "s" : ""} back to an earlier state left out`, fill: cssVar("--muted"), fontSize: 11 } }] : [],
    series: [{
      type: "sankey", left: 8, right: 110, top: 8, bottom: dropped ? 24 : 8,
      nodeWidth: 14, nodeGap: 12, draggable: false, layoutIterations: 64,
      data: names.map((n) => ({ name: n, itemStyle: { color: colors.color(n), borderWidth: 0 } })),
      links,
      lineStyle: { color: "gradient", opacity: dark() ? 0.45 : 0.35, curveness: 0.5 },
      label: { color: cssVar("--text"), fontSize: 12, textBorderColor: cssVar("--panel"), textBorderWidth: 3 },
      labelLayout: { hideOverlap: true }, // narrow panels; the tooltip names them
      emphasis: { focus: "adjacency", lineStyle: { opacity: 0.7 } },
    }],
  };
}

// quantile of sorted numbers, linear between neighbours
function quantile(s, q) {
  const pos = (s.length - 1) * q, lo = Math.floor(pos);
  return lo + 1 < s.length ? s[lo] + (s[lo + 1] - s[lo]) * (pos - lo) : s[lo];
}

// --- boxplot: per x value the spread of y: box from the 25th to the 75th
// percentile, line at the median, whiskers to the farthest values within
// 1.5 box lengths; values beyond are dots.

function boxplotOption(d) {
  const b = base();
  const xi = col(d, d.x), yi = col(d, d.y[0]);
  const groups = new Map();
  for (const r of d.rows) {
    const k = key(r[xi]), v = toNum(r[yi]);
    if (!groups.has(k)) groups.set(k, []);
    if (v != null) groups.get(k).push(v);
  }
  const cats = [...groups.keys()];
  const stats = [], outliers = [];
  cats.forEach((k, i) => {
    const s = groups.get(k).sort((a, b) => a - b);
    if (!s.length) { stats.push([]); return; }
    const q1 = quantile(s, 0.25), med = quantile(s, 0.5), q3 = quantile(s, 0.75), iqr = q3 - q1;
    const lo = s.find((v) => v >= q1 - 1.5 * iqr), hi = s.findLast((v) => v <= q3 + 1.5 * iqr);
    stats.push([lo, q1, med, q3, hi, s.length]);
    for (const v of s) if (v < lo || v > hi) outliers.push([i, v]);
  });
  const c = PALETTE[mode()][0];
  const f = (v) => esc(fmtNum(v));
  return {
    ...b,
    grid: grid(b, false, []),
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p) => {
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
function niceStep(raw) {
  const p = 10 ** Math.floor(Math.log10(raw)), f = raw / p;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 2.5 ? 2.5 : f <= 5 ? 5 : 10) * p;
}

// --- histogram: how many rows fall in each range of x; with colour, the
// counts stack per colour value.

function histogramOption(d) {
  const b = base();
  const xi = col(d, d.x), ci = d.color ? col(d, d.color) : -1;
  const vals = d.rows.map((r) => ({ v: toNum(r[xi]), g: ci >= 0 ? key(r[ci]) : "all" })).filter((e) => e.v != null && Number.isFinite(e.v));
  const xs = vals.map((e) => e.v);
  const min = Math.min(...xs), max = Math.max(...xs);
  const n = Math.min(30, Math.max(5, Math.ceil(Math.sqrt(xs.length))));
  const step = max > min ? niceStep((max - min) / n) : 1;
  const start = Math.floor(min / step) * step;
  const bins = Math.min(200, Math.floor((max - start) / step) + 1);
  const edge = (i) => +(start + i * step).toFixed(10);
  const colors = ci >= 0 ? colorMap(vals.map((e) => e.g)) : null;
  const groups = colors ? colors.order : ["all"];
  const counts = new Map(groups.map((g) => [g, new Array(bins).fill(0)]));
  for (const e of vals) counts.get(e.g)[Math.min(bins - 1, Math.floor((e.v - start) / step))]++;
  const cats = Array.from({ length: bins }, (_, i) => `${edge(i)}–${edge(i + 1)}`);
  return {
    ...b,
    grid: { ...grid(b, !!colors, []), bottom: 28 },
    legend: { ...b.legend, show: !!colors },
    tooltip: { ...b.tooltip, trigger: "axis", axisPointer: { type: "shadow" },
      formatter: (ps) => `${esc(d.x)} ${esc(cats[ps[0].dataIndex])}<br>` +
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
const dayKey = (t) => { const x = new Date(t); return `${x.getFullYear()}-${p2(x.getMonth() + 1)}-${p2(x.getDate())}`; };

function calendarSpan(d) {
  const xi = col(d, d.x);
  const ts = d.rows.map((r) => toTime(r[xi])).filter((t) => t != null);
  if (!ts.length) return null;
  // at least twelve weeks, so a few days still read as a calendar
  const last = Math.max(...ts), first = Math.min(Math.max(Math.min(...ts), last - 365 * DAY), last - 83 * DAY);
  const monday = (t) => { const x = new Date(t); return t - ((x.getDay() + 6) % 7) * DAY; };
  return { first, last, weeks: Math.round((monday(last) - monday(first)) / (7 * DAY)) + 1 };
}

function calendarCell(d, width) {
  const span = calendarSpan(d);
  return span ? Math.max(10, Math.min(26, Math.floor((width - 56) / span.weeks))) : 16;
}

function calendarOption(d, el) {
  const b = base();
  const xi = col(d, d.x), vi = col(d, d.value);
  const span = calendarSpan(d);
  const sums = new Map();
  for (const r of d.rows) {
    const t = toTime(r[xi]), v = toNum(r[vi]);
    if (t == null || t < span.first - DAY || v == null) continue;
    const k = dayKey(t);
    sums.set(k, (sums.get(k) ?? 0) + v);
  }
  const vals = [...sums.values()];
  const lo = Math.min(0, ...vals), hi = Math.max(1, ...vals);
  const cs = calendarCell(d, el.clientWidth);
  return {
    ...b,
    tooltip: { ...b.tooltip, trigger: "item",
      formatter: (p) => `${esc(new Date(p.value[0]).toDateString())}<br>${esc(d.value)}: <strong>${esc(fmtNum(p.value[1]))}</strong>` },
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

// --- mount

const BUILD = { bar: barOption, line: lineOption, timeline: timelineOption, scatter: scatterOption, heatmap: heatmapOption,
  pie: pieOption, sankey: sankeyOption, boxplot: boxplotOption, histogram: histogramOption, calendar: calendarOption };

function height(d, el) {
  const distinct = (name) => new Set(d.rows.map((r) => r[col(d, name)])).size;
  if (d.type === "calendar") return 24 + 7 * calendarCell(d, el.clientWidth) + 48;
  if (d.type === "pie") return 300 + Math.ceil(distinct(d.x) / 3) * 22;
  if (d.type === "sankey") return Math.max(280, Math.min(640, (distinct(d.x) + distinct(d.y[0])) * 22));
  if (d.type === "timeline") return Math.max(160, 56 + distinct(d.y[0]) * 36 + (d.rows.length > 60 ? 32 : 0));
  if (d.type === "heatmap") return Math.max(180, 80 + distinct(d.y[0]) * 28);
  return 320;
}

function mount(el) {
  const d = JSON.parse(el.dataset.chart);
  let chart;
  const draw = () => {
    el.style.height = height(d, el) + "px";
    chart?.dispose();
    chart = echarts.init(el, null, { renderer: "svg" });
    chart.setOption(BUILD[d.type](d, el));
    if (d.links) {
      chart.on("click", (p) => {
        const href = p.data && p.data.row != null && d.links[p.data.row];
        if (href) location.href = href;
      });
    }
  };
  draw();
  // the calendar's cells follow the width: draw it anew
  let w = el.clientWidth;
  new ResizeObserver(() => {
    if (d.type === "calendar" && Math.abs(el.clientWidth - w) > 8) { w = el.clientWidth; draw(); }
    else chart.resize();
  }).observe(el);
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", draw);
  document.addEventListener("themechange", draw);
}

document.querySelectorAll("[data-chart]").forEach(mount);
// for panels that arrive after the page (app.js loads them)
window.runbookCharts = (root) => root.querySelectorAll("[data-chart]").forEach(mount);
