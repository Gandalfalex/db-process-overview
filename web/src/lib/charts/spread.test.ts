import { expect, test } from "vitest";
import { spread } from "./spread";

test("nodes fill the box, connected ones closer, always the same", () => {
  const names = ["a", "b", "c", "d", "e", "f"];
  const edges = [["a", "b"], ["b", "c"], ["c", "a"], ["d", "e"], ["e", "f"], ["f", "d"], ["c", "d"], ["a", "a"]].map(([source, target]) => ({ source, target }));
  const at = spread(names, edges, 400, 200);
  expect(at.every(([x, y]) => x >= 0 && x <= 400 && y >= 0 && y <= 200)).toBe(true);
  const far = (i: number, j: number) => Math.hypot((at[i][0] - at[j][0]) / 400, (at[i][1] - at[j][1]) / 200);
  expect(far(2, 3)).toBeLessThan(far(0, 4));
  expect(spread(names, edges, 400, 200)).toEqual(at);
});

test("one node sits in the middle", () => {
  expect(spread(["a"], [], 400, 200)).toEqual([[200, 100]]);
  expect(spread([], [], 400, 200)).toEqual([]);
});
