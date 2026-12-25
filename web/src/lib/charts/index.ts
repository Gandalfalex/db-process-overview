// Builds the ECharts options of every chart type from the rows of a result.
import { placedMarks, xAxisOf, type Placed } from "../marks";
import type { ChartData } from "../result";
import { col, css, ZOOM_FROM } from "./base";
import { bar, boxplot, candlestick, histogram, line, scatter, timeline } from "./cartesian";
import { calendar, calendarCell, heatmap } from "./cells";
import { clamp, extent, niceStep } from "./numbers";
import { gauge, graph, pie, sankey, treemap } from "./parts";

const distinct = (d: ChartData, ...names: (string | undefined)[]) => new Set(names.flatMap((n) => { const i = col(d, n); return d.rows.map((r) => r[i]); })).size;

interface ChartKind {
  option: (d: ChartData, width: number, height: number) => any;
  height?: (d: ChartData, width: number) => number;
}
const KINDS: Record<string, ChartKind> = {
  bar: { option: bar },
  line: { option: line },
  scatter: { option: scatter },
  boxplot: { option: boxplot },
  histogram: { option: histogram },
  candlestick: { option: candlestick },
  timeline: { option: timeline, height: (d) => Math.max(160, 56 + distinct(d, d.y[0]) * 36 + (d.rows.length > ZOOM_FROM ? 32 : 0)) },
  heatmap: { option: heatmap, height: (d) => Math.max(180, 80 + distinct(d, d.y[0]) * 28) },
  calendar: { option: calendar, height: (d, width) => 72 + 7 * calendarCell(d, width) },
  pie: { option: pie, height: (d) => 300 + Math.ceil(distinct(d, d.x) / 3) * 22 },
  treemap: { option: treemap, height: () => 340 },
  gauge: { option: gauge, height: (d) => (d.marks?.length ? 236 : 210) },
  sankey: { option: sankey, height: (d) => clamp((distinct(d, d.x) + distinct(d, d.y[0])) * 22, 280, 640) },
  graph: { option: graph, height: (d) => clamp(200 + distinct(d, d.x, d.y[0]) * 24, 340, 640) },
};

/** The chart's options and its height, for a box of this width. */
export function drawChart(d: ChartData, width: number) {
  const kind = KINDS[d.type], height = kind.height?.(d, width) ?? 320;
  const option = {
    backgroundColor: "transparent",
    textStyle: { fontFamily: "system-ui, -apple-system, Segoe UI, sans-serif", color: css("text") },
    ...kind.option(d, width, height),
  };
  if (option.xAxis) addMarks(d, option);
  if (d.pickable) addPicking(option);
  return { option, height };
}

// --- marks: lines and bands at fixed values, and the picked time range

function addMarks(d: ChartData, option: any) {
  const marks = placedMarks(d);
  if (!marks.length) return;
  option.series = [...option.series, ...markSeries(d, marks)];
  // make room for those beyond the values
  const ys = marks.flatMap((m) => (m.axis === "y" ? [m.from, m.to ?? m.from] : []));
  if (!ys.length) return;
  const [lo, hi] = extent(ys);
  const nice = (v: number, span: number, round: (x: number) => number) => {
    const step = niceStep((span || Math.abs(v) || 1) / 5);
    return +(round(v / step) * step).toFixed(10);
  };
  option.yAxis.max = (v: any) => (hi > v.max ? nice(hi, hi - Math.min(v.min, lo), Math.ceil) : null);
  option.yAxis.min = (v: any) => (lo < v.min && (lo < 0 || option.yAxis.scale) ? nice(lo, Math.max(v.max, hi) - lo, Math.floor) : null);
}

function markSeries(d: ChartData, marks: Placed[]) {
  const buckets = xAxisOf(d).kind === "category" && d.type !== "line";
  const text = css("text"), accent = css("accent"), panel = css("panel");
  const draw = (of: Placed[], front: boolean) => (params: any, api: any) => {
    const m = of[params.dataIndex], band = m.to != null, color = m.picked ? accent : text;
    const { x: left, y: top, width, height } = params.coordSys, right = left + width, bottom = top + height;
    const pos = (v: number): number => (m.axis === "x" ? api.coord([v, 0])[0] : api.coord([0, v])[1]);
    const area = (x: number, y: number, w: number, h: number) =>
      ({ type: "rect", shape: { x, y, width: Math.max(w, 1), height: Math.max(h, 1) }, style: { fill: color, opacity: 0.1 } });
    const rule = (x1: number, y1: number, x2: number, y2: number) =>
      ({ type: "line", shape: { x1, y1, x2, y2 }, style: { stroke: color, lineWidth: 1.5, lineDash: [5, 4] } });
    const words = (x: number, y: number, align: string, verticalAlign: string) =>
      ({ type: "text", style: { x, y, text: m.label, align, verticalAlign, fill: color, fontSize: 11, stroke: panel, lineWidth: 3 } });
    // a band goes behind the data, its label in front
    const parts = (shape: object, label: object) => ({ type: "group", children: !band ? [shape, label] : [front ? label : shape] });

    const half = m.axis === "x" && band && buckets ? api.size([1, 0])[0] / 2 : 0; // whole buckets
    let [a, z] = [pos(m.from) - half, pos(m.to ?? m.from) + half].sort((p, q) => p - q);
    if (m.axis === "x") {
      if (z < left || a > right) return null;
      a = Math.max(a, left);
      z = Math.min(z, right);
      return parts(band ? area(a, top, z - a, height) : rule(a, top, a, bottom),
        a > right - 80 ? words(z - 4, top + 2, "right", "top") : words(a + 4, top + 2, "left", "top"));
    }
    if (z < top || a > bottom) return null;
    a = Math.max(a, top);
    z = Math.min(z, bottom);
    return parts(band ? area(left, a, width, z - a) : rule(left, a, right, a),
      band || a - top < 16 ? words(right - 4, a + (band ? 2 : 3), "right", "top") : words(right - 4, a - 3, "right", "bottom"));
  };
  // marks do not count as data: no axis is stretched, nothing is in the tooltip
  const series = (of: Placed[], front: boolean) => (of.length ? [{
    type: "custom", silent: true, clip: true, z: front ? 5 : 1, tooltip: { show: false }, encode: { x: -1, y: -1 }, animation: false,
    renderItem: draw(of, front), data: of.map(() => [0]),
  }] : []);
  return [...series(marks.filter((m) => m.to != null), false), ...series(marks, true)];
}

/** Dragging over the chart picks a time range (ChartBox); zooming is left to the wheel and the slider. */
function addPicking(option: any) {
  const color = css("accent");
  option.toolbox = { show: false };
  option.brush = { toolbox: [], xAxisIndex: 0, brushMode: "single", transformable: false, throttleType: "debounce", throttleDelay: 100,
    brushStyle: { color, opacity: 0.18, borderColor: color, borderWidth: 1 }, outOfBrush: { colorAlpha: 1 }, inBrush: { colorAlpha: 1 } };
  option.dataZoom = option.dataZoom.map((z: any) => (z.type === "inside" ? { ...z, moveOnMouseMove: false } : z));
}
