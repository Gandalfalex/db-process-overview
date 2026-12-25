import { expect, test } from "vitest";
import type { Cell, RunResult } from "../types";
import { age, chartData, markdown, viewKind, visibleRows } from "./result";

function result(rows: Cell[][], more: Partial<RunResult> = {}): RunResult {
  return {
    project: "p", query: "q", datasource: "prod", params: {}, url: "/q/p/q", rows, truncated: false, duration_ms: 1, cached: false,
    columns: [{ name: "ID", type: "NUMBER" }, { name: "MSG", type: "VARCHAR2" }], fetched_at: "2026-12-11T10:00:00+01:00", chart: { type: "table" }, ...more,
  };
}

test("numbers sort as numbers, NULL last in both directions", () => {
  const r = result([["10", "b"], [null, "a"], ["9", null], ["100", "a2"], ["2", "a10"]]);
  expect(visibleRows(r, "", { column: 0, descending: false })).toEqual([4, 2, 0, 3, 1]);
  expect(visibleRows(r, "", { column: 0, descending: true })).toEqual([3, 0, 2, 4, 1]);
  expect(visibleRows(r, "", { column: 1, descending: false })).toEqual([1, 3, 4, 0, 2]);
  expect(visibleRows(r, "A1", null)).toEqual([4]);
});

test("without rows there is no chart", () => {
  const chart = { type: "bar" };
  expect([viewKind(result([], { chart })), viewKind(result([["1", "a"]], { chart }))]).toEqual(["table", "bar"]);
});

test("times are drawn in order, with their links", () => {
  const rows = [["2", "2026-01-02"], ["9", null], ["1", "2026-01-01"], ["3", "2026-01-02"]];
  const d = chartData(result(rows, { chart: { type: "bar", x: "MSG" }, link: { column: "ID", query: "x", param: "id" } }), (_r, _l, v) => v);
  expect(d.links).toEqual(["1", "2", "3", "9"]);
  expect(chartData(result([["1", "b"], ["2", "a"]], { chart: { type: "bar", x: "MSG" } }), () => "").rows).toEqual([["1", "b"], ["2", "a"]]);
});

test("a mark links like its row's cell; NULL does not", () => {
  const r = result([["1", "a"], [null, "b"]], { link: { column: "ID", query: "x", param: "id" } });
  expect(chartData(r, (_r, l, v) => `/${l.query}?${v}`).links).toEqual(["/x?1", ""]);
});

test("a result as Markdown", () => {
  const r = result([["1", "a|b\nc"], ["2", null]], { params: { b: "2", a: "x|y" } });
  const text = markdown("Errors", r);
  expect(text).toContain("**Errors** (p/q, prod, ");
  expect(text).toContain("\na = x\\|y, b = 2\n");
  expect(text).toContain("\n| ID | MSG |\n| --- | --- |\n| 1 | a\\|b c |\n| 2 | NULL |\n");
  expect(markdown("Errors", result(Array.from({ length: 102 }, () => ["3", "z"])))).toContain("First 100 of 102 rows.");
  expect(markdown("Errors", result([]))).toContain("No rows.");
});

test("the age of a cached result", () => {
  const t = Date.parse("2026-12-11T10:00:00Z");
  expect(age("2026-12-11T09:59:20Z", t)).toBe("40 s ago");
  expect(age("2026-12-11T09:55:00Z", t)).toBe("5 min ago");
});
