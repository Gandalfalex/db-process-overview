// The charts without axes: parts of a whole, one number, and flows.
import { isDark } from "../../theme";
import { placedMarks } from "../marks";
import { key } from "../palette";
import type { ChartData } from "../result";
import { col, colorsOf, css, cursor, esc, groupsOf, itemTip, labels, legend, lines, muted, openHint, palette, strong, sumBy, type Hit } from "./base";
import { clamp, extent, fmtNum, toNum } from "./numbers";
import { spread } from "./spread";

const percent = (v: number, total: number) => (total ? Math.round((v / total) * 100) : 0) + "%";

// --- pie: the share of each x value as a donut, the total in the middle

export function pie(d: ChartData) {
  const xi = col(d, d.x), sums = sumBy(d, d.y[0], (r) => key(r[xi])), colors = colorsOf([...sums.keys()]);
  const names = labels(colors.order);
  const data = colors.order.map((x, i) => ({ name: names[i], ...sums.get(x)!, itemStyle: { color: colors.color(x) } }));
  const total = data.reduce((n, x) => n + x.value, 0), shares = new Map(data.map((x) => [x.name, percent(x.value, total)]));
  return {
    title: { text: fmtNum(total), subtext: d.y[0], left: "center", top: 104, itemGap: 2,
      textStyle: { color: css("text"), fontSize: 22, fontWeight: 600 }, subtextStyle: { color: css("muted"), fontSize: 11 } },
    tooltip: itemTip((p) => lines(`${esc(d.x)} ${strong(p.name)}`, `${esc(d.y[0])}: ${esc(fmtNum(p.value))} · ${p.percent}%`, openHint(d, p.data.row))),
    // names and shares sit in the legend below: outside labels do not fit
    // a narrow panel
    legend: { ...legend(), top: "auto", bottom: 0, left: "center", itemGap: 12, formatter: (name: string) => `${name}  ${shares.get(name)}` },
    series: [{
      type: "pie", radius: [70, 108], center: ["50%", 130], data, cursor: cursor(d),
      itemStyle: { borderColor: css("panel"), borderWidth: 2, borderRadius: 4 },
      label: { show: false }, labelLine: { show: false }, emphasis: { scaleSize: 4 },
    }],
  };
}

// --- treemap: a box per x value, as large as y; with a colour column, the
// boxes of one value sit together

/** The text colour that reads better on a box of colour hex. */
function ink(hex: string) {
  const [r, g, b] = [1, 3, 5].map((i) => { const c = parseInt(hex.slice(i, i + 2), 16) / 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.179 ? "#1d1d1b" : "#ffffff";
}

export function treemap(d: ChartData) {
  const xi = col(d, d.x), panel = css("panel");
  const groups = groupsOf(d, "").map(({ value: name, color, rows }) => ({
    name,
    children: [...sumBy(d, d.y[0], (r) => key(r[xi]), rows)].filter(([, x]) => x.value > 0)
      .map(([box, x]) => ({ name: box, ...x, group: name, itemStyle: { color }, label: { color: ink(color) } })),
  })).filter((g) => g.children.length);
  const total = groups.flatMap((g) => g.children).reduce((n, x) => n + x.value, 0);
  return {
    tooltip: itemTip((p) => (p.name ? lines(p.data.group && muted(esc(p.data.group)), strong(p.name),
      `${esc(d.y[0])}: ${esc(fmtNum(p.value))} · ${percent(p.value, total)}`, openHint(d, p.data.row)) : "")),
    series: [{
      type: "treemap", left: 0, right: 0, top: 0, bottom: 0, roam: false, nodeClick: false, breadcrumb: { show: false }, cursor: cursor(d),
      data: d.color ? groups : groups[0]?.children ?? [],
      label: { fontSize: 12, lineHeight: 16, formatter: (p: any) => `${p.name}\n${fmtNum(p.value)}`, overflow: "truncate" },
      levels: [
        { itemStyle: { gapWidth: d.color ? 6 : 2, borderWidth: 0, borderColor: panel } },
        d.color
          ? { itemStyle: { gapWidth: 2, borderWidth: 0, borderColor: panel }, upperLabel: { show: true, height: 22, color: css("text"), fontSize: 12, fontWeight: 600 } }
          : { itemStyle: { borderColor: panel } },
      ],
    }],
  };
}

// --- gauge: one number on a scale from 0 to the value column, or to 100;
// marks are ticks and bands along the outside

export function gauge(d: ChartData) {
  const [row] = d.rows, v = toNum(row[col(d, d.y[0])]), end = toNum(row[col(d, d.value)]) || 100, marks = placedMarks(d);
  const arc = { type: "gauge", min: 0, max: end, startAngle: 210, endAngle: -30, center: ["50%", 130], splitLine: { show: false }, axisTick: { show: false } };
  // where the outer ring changes: clear, but for the marks
  const at = (x: number) => clamp(x / end, 0, 1);
  const spans = marks.map((m) => (m.to == null ? [clamp(at(m.from) - 0.007, 0, 1), clamp(at(m.from) + 0.007, 0, 1)] : [at(m.from), at(m.to)]));
  const edges = [...new Set([...spans.flat(), 1])].sort((a, b) => a - b);
  const ring = edges.map((e, i) => {
    const mid = (e + (edges[i - 1] ?? 0)) / 2, hit = spans.findIndex(([a, z]) => mid >= a && mid <= z);
    return [e, hit < 0 ? "transparent" : css(marks[hit].to == null ? "text" : "muted")];
  });
  const notes = marks.map((m) => `${m.label && m.label + " "}${fmtNum(m.from)}${m.to == null ? "" : "–" + fmtNum(m.to)}`).join(" · ");
  return {
    title: { text: notes, left: "center", bottom: 0, textStyle: { color: css("muted"), fontSize: 12, fontWeight: 400 } },
    series: [
      { ...arc, radius: 104, pointer: { show: false }, splitNumber: 1,
        progress: { show: v != null, width: 16, itemStyle: { color: palette()[0] } },
        axisLine: { lineStyle: { width: 16, color: [[1, css("line")]] } },
        axisLabel: { distance: 12, color: css("muted"), fontSize: 11, formatter: fmtNum },
        title: { show: true, offsetCenter: [0, 22], color: css("muted"), fontSize: 11 },
        detail: { offsetCenter: [0, -8], color: css("text"), fontSize: 28, fontWeight: 600, formatter: () => fmtNum(v) },
        data: [{ value: v ?? 0, name: d.y[0] }] },
      ...(marks.length ? [{ ...arc, radius: 115, silent: true, pointer: { show: false }, progress: { show: false },
        axisLine: { lineStyle: { width: 10, color: ring } }, axisLabel: { show: false }, detail: { show: false }, data: [] }] : []),
    ],
  };
}

// --- flows from x to y

interface Flow { source: string; target: string; value: number }

/** What flows from each x to each y; without a value column each row counts once. */
function flowsOf(d: ChartData): Flow[] {
  const xi = col(d, d.x), yi = col(d, d.y[0]);
  return [...sumBy(d, d.value, (r) => JSON.stringify([key(r[xi]), key(r[yi])]))].filter(([, x]) => x.value > 0)
    .map(([k, { value }]) => { const [source, target]: string[] = JSON.parse(k); return { source, target, value }; });
}

const flowTip = (what: string, ofNode: string) => itemTip((p: Hit) => (p.dataType === "edge"
  ? lines(`${esc(p.data.source)} → ${esc(p.data.target)}`, `${esc(what)}: ${strong(fmtNum(p.data.value))}`)
  : lines(strong(p.name), ofNode + esc(fmtNum(p.value)))));

const flowLabel = () => ({ color: css("text"), fontSize: 12, textBorderColor: css("panel"), textBorderWidth: 3 });

// --- sankey: as wide as value. ECharts needs a graph without cycles: the
// weakest flows that lead back to an earlier state are left out, and the
// chart says how many

function withoutCycles(flows: Flow[]) {
  const next = new Map<string, string[]>(), kept: Flow[] = [];
  const reaches = (from: string, to: string) => {
    const seen = new Set([from]);
    for (const at of seen) for (const n of next.get(at) ?? []) seen.add(n); // grows while it is walked
    return seen.has(to);
  };
  for (const f of flows.toSorted((a, b) => b.value - a.value)) {
    if (reaches(f.target, f.source)) continue;
    next.set(f.source, [...(next.get(f.source) ?? []), f.target]);
    kept.push(f);
  }
  return kept;
}

export function sankey(d: ChartData) {
  const flows = flowsOf(d), links = withoutCycles(flows), dropped = flows.length - links.length;
  const names = [...new Set(links.flatMap((f) => [f.source, f.target]))], colors = colorsOf(names);
  return {
    tooltip: flowTip(d.value!, ""),
    graphic: dropped ? [{ type: "text", left: 0, bottom: 0,
      style: { text: `${dropped} transition${dropped > 1 ? "s" : ""} back to an earlier state left out`, fill: css("muted"), fontSize: 11 } }] : [],
    series: [{
      type: "sankey", left: 8, right: 110, top: 8, bottom: dropped ? 24 : 8,
      nodeWidth: 14, nodeGap: 12, draggable: false, layoutIterations: 64,
      data: names.map((name) => ({ name, itemStyle: { color: colors.color(name), borderWidth: 0 } })), links,
      lineStyle: { color: "gradient", opacity: isDark() ? 0.45 : 0.35, curveness: 0.5 },
      label: flowLabel(), labelLayout: { hideOverlap: true }, // narrow panels; the tooltip names them
      emphasis: { focus: "adjacency", lineStyle: { opacity: 0.7 } },
    }],
  };
}

// --- graph: what connects to what, as nodes and arrows; unlike a sankey it
// can show ways back

export function graph(d: ChartData, width: number, height: number) {
  const flows = flowsOf(d), weights = new Map<string, number>();
  for (const f of flows) for (const n of new Set([f.source, f.target])) weights.set(n, (weights.get(n) ?? 0) + f.value);
  const names = [...weights.keys()], colors = colorsOf(names), spots = spread(names, flows, Math.max(100, width - 120), height - 74);
  const [, most] = extent(weights.values(), 1, 1), [, widest] = extent(flows.map((f) => f.value), 1, 1), what = d.value || "rows";
  return {
    tooltip: flowTip(what, `${esc(what)} in and out: `),
    series: [{
      type: "graph", layout: "none", left: 60, right: 60, top: 30, bottom: 44, roam: false,
      data: [...weights].map(([name, value], i) => ({ id: name, name, value, x: spots[i][0], y: spots[i][1], symbolSize: 14 + 30 * Math.sqrt(value / most),
        itemStyle: { color: colors.color(name), borderColor: css("panel"), borderWidth: 2 } })),
      links: flows.map((f) => ({ ...f, lineStyle: { width: 1 + 6 * Math.sqrt(f.value / widest) } })),
      edgeSymbol: ["none", "arrow"], edgeSymbolSize: [0, 9],
      lineStyle: { color: "source", opacity: 0.5, curveness: 0.18 },
      label: { ...flowLabel(), show: true, position: "bottom" }, labelLayout: { hideOverlap: true },
      emphasis: { focus: "adjacency", lineStyle: { opacity: 0.9 } },
    }],
  };
}
