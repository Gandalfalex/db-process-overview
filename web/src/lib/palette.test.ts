import { expect, test } from "vitest";
import { colorMap, OTHER, PALETTE } from "./palette";

test("both modes have the same slots, all different", () => {
  expect([PALETTE.light.length, PALETTE.dark.length]).toEqual([32, 32]);
  for (const p of Object.values(PALETTE)) expect(new Set(p).size).toBe(p.length);
});

test("a value keeps its colour when others come and go", () => {
  const all = colorMap(["100", "200", "300", "400", "500", "600"], "light");
  for (const some of [["600", "300"], ["100"], ["500", "200", "400"]]) {
    const m = colorMap(some, "light");
    for (const v of some) expect(m.color(v)).toBe(all.color(v));
  }
});

test("values on one chart differ until the palette is used up", () => {
  const n = PALETTE.light.length;
  const values = Array.from({ length: n + 3 }, (_, i) => "v" + i);
  const m = colorMap(values, "light");
  const colors = values.map(m.color);
  expect(new Set(colors).size).toBe(n + 1);
  expect(colors.filter((c) => c === OTHER.light).length).toBe(3);
});
