import { expect, test } from "vitest";
import type { Mark } from "../types";
import { canPick, pickedTimes, placedMarks } from "./marks";
import type { ChartData } from "./result";

const H = 3600000;
const at = (s: string) => new Date(s).getTime();
const chart = (type: string, x: string[], marks: Mark[] = []): ChartData =>
  ({ type, x: "T", y: ["N"], columns: ["T", "N"], rows: x.map((v) => [v, "1"]), marks });
const hours = ["2026-01-05 08:00:00", "2026-01-05 09:00:00", "2026-01-05 10:00:00"];
const spans = (d: ChartData) => placedMarks(d).map((m) => [m.from, m.to]);

test("marks on bars go to the bucket that holds their time", () => {
  expect(spans(chart("bar", hours, [{ x: ["2026-01-05 09:30"] }]))).toEqual([[1, null]]);
  expect(spans(chart("bar", hours, [{ x: ["2026-01-05 10:59"] }]))).toEqual([[2, null]]);
  expect(spans(chart("bar", hours, [{ x: ["2026-01-05 09:00", "2026-01-05 11:00"] }]))).toEqual([[1, 2]]);
  expect(spans(chart("bar", hours, [{ x: ["2026-01-05 11:00"] }, { x: ["2026-01-04"] }, { x: ["2025-01-01", "2025-01-02"] }]))).toEqual([]);
});

test("marks on categories, times and values", () => {
  expect(spans(chart("bar", ["NEW", "SENT", "DONE"], [{ x: ["SENT"] }, { x: ["NEW", "DONE"] }, { x: ["GONE"] }]))).toEqual([[1, null], [0, 2]]);
  expect(spans(chart("line", hours, [{ x: ["2026-01-05T09:30"] }, { y: ["60"] }, { y: ["30", "60"] }])))
    .toEqual([[at("2026-01-05T09:30"), null], [60, null], [30, 60]]);
  expect(spans(chart("scatter", ["1", "2"], [{ x: ["1.5"] }, { x: ["soon"] }]))).toEqual([[1.5, null]]);
});

test("a range is picked in whole buckets on bars, freely on a time axis", () => {
  const t0 = at("2026-01-05T08:00"), bars = chart("bar", hours);
  expect(pickedTimes(bars, [0, 1])).toEqual([t0, t0 + 2 * H]);
  expect(pickedTimes(bars, [1, 7])).toEqual([t0 + H, t0 + 3 * H]); // the last bucket ends, too
  expect(pickedTimes(chart("line", hours), [t0 + 5, t0 + 9])).toEqual([t0 + 5, t0 + 9]);
  expect([canPick(bars), canPick(chart("bar", ["NEW"]))]).toEqual([true, false]);
});

test("the last day of daily bars ends at midnight, also when the clock changes", () => {
  const days = ["2026-03-27", "2026-03-28", "2026-03-29"];
  expect(pickedTimes(chart("bar", days), [2, 2])).toEqual([at("2026-03-29T00:00"), at("2026-03-30T00:00")]);
});

test("the last month of monthly bars ends with the month", () => {
  const months = ["2026-02-01", "2026-03-01", "2026-04-01", "2026-05-01"];
  expect(pickedTimes(chart("bar", months), [3, 3])).toEqual([at("2026-05-01T00:00"), at("2026-06-01T00:00")]);
});
