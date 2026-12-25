import * as echarts from "echarts/core";
import { beforeAll, describe, expect, test, vi } from "vitest";
import "../echarts";
import type { Cell } from "../../types";
import type { ChartData } from "../result";
import { drawChart } from "./index";

vi.mock("../../theme", () => ({ isDark: () => false }));
beforeAll(() => {
  vi.stubGlobal("document", { documentElement: {}, createElement: () => ({ getContext: () => null }) });
  vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: () => "#123456" }));
});

const COLUMNS = ["T", "NAME", "KIND", "N", "M", "O", "P", "T2"];
const ROWS: Cell[][] = [
  ["2026-01-05 08:00:00", "a", "x", "1", "2", "3", "4", "2026-01-05 08:20:00"],
  ["2026-01-05 09:00:00", "b", "y", "5", "7", "3", "4", null],
  ["2026-01-05 10:00:00", "c", "x", "2.5", null, "3", "4", null],
  ["2026-01-05 11:00:00", "a", "y", "4", "2", "3", "4", null],
];
const CHARTS: Record<string, Partial<ChartData>> = {
  bar: { x: "T", y: ["N"], color: "KIND", line: ["M"] },
  line: { x: "T", y: ["N", "M"] },
  scatter: { x: "N", y: ["M"], color: "KIND" },
  timeline: { x: "T", x_end: "T2", y: ["NAME"], color: "KIND" },
  boxplot: { x: "KIND", y: ["N"] },
  histogram: { x: "N", color: "KIND" },
  candlestick: { x: "T", y: ["N", "M", "O", "P"] },
  heatmap: { x: "NAME", y: ["KIND"], value: "N" },
  calendar: { x: "T", value: "N" },
  pie: { x: "NAME", y: ["N"] },
  treemap: { x: "NAME", y: ["N"], color: "KIND" },
  gauge: { y: ["N"], value: "M", marks: [{ y: ["1"] }] },
  sankey: { x: "NAME", y: ["KIND"], value: "N" },
  graph: { x: "NAME", y: ["KIND"] },
};

const data = (type: string, rows = ROWS, more: Partial<ChartData> = {}): ChartData => ({ type, y: [], columns: COLUMNS, rows, ...CHARTS[type], ...more });

function svg(d: ChartData) {
  const { option, height } = drawChart(d, 600);
  const chart = echarts.init(null, null, { renderer: "svg", ssr: true, width: 600, height });
  chart.setOption({ ...option, animation: false });
  const out = chart.renderToSVGString();
  chart.dispose();
  return out;
}

describe.each(Object.keys(CHARTS))("%s", (type) => {
  test("draws", () => {
    const out = svg(data(type));
    expect(out.match(/<path/g)!.length).toBeGreaterThan(1);
    expect(out).not.toContain("NaN");
  });
  // the server only sends rows that can be drawn, but not every cell can be
  test.each([["NULL", null], ["text", "?"]])("survives only %s", (_, cell) => {
    expect(svg(data(type, [COLUMNS.map(() => cell)]))).not.toContain("NaN");
  });
});

test("lines on a time axis join their own rows, and break at NULL", () => {
  const rows = [["1", "x", "1"], ["2", "y", "1"], ["3", "x", null], ["4", "x", "2"]].map(([day, kind, n]) => [`2026-01-0${day}`, null, kind, n]);
  const { series } = drawChart(data("line", rows as Cell[][], { y: ["N"], color: "KIND" }), 600).option;
  expect(series.map((s: any) => s.data.map((p: any) => p[1]))).toEqual([[1, null, 2], [1]]);
});

test("the years are shown when there are several", () => {
  const names = (...days: string[]) => drawChart(data("bar", days.map((t) => [t, null, null, "1"]), { color: undefined, line: undefined }), 600).option.xAxis.data;
  expect(names("2026-01-01", "2026-02-01")).toEqual(["01-01", "02-01"]);
  expect(names("2025-12-31 10:00:00", "2026-01-01 11:30:00")).toEqual(["2025-12-31 10:00", "2026-01-01 11:30"]);
});

test("a sankey leaves out the weakest way back", () => {
  const rows = [["a", "b", "9"], ["b", "c", "5"], ["c", "a", "1"]].map(([a, b, n]) => [null, a, b, n]);
  const [s] = drawChart(data("sankey", rows), 600).option.series;
  expect(s.links.map((l: any) => l.source + l.target)).toEqual(["ab", "bc"]);
});
