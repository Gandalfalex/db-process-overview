import { expect, test } from "vitest";
import { add, drop, tidy } from "./layout";

const rows = (...r: string[]) => r.map((x) => [...x].map((query) => ({ query, width: 1 })));
const text = (r: ReturnType<typeof rows>) => r.map((x) => x.map((p) => p.query).join("")).join("|");
function dropped(start: string[], from: [number, number], to: Parameters<typeof drop>[2]) {
  const r = rows(...start);
  drop(r, { row: from[0], panel: from[1] }, to);
  return text(tidy(r));
}

test("dropping a panel", () => {
  expect(dropped(["abc"], [0, 0], { row: 0, panel: 2 })).toBe("bac"); // before c
  expect(dropped(["abc"], [0, 2], { row: 0, panel: 0 })).toBe("cab");
  expect(dropped(["abc"], [0, 0], { row: 0 })).toBe("bca"); // to the end
  expect(dropped(["ab", "c"], [1, 0], { row: 0, panel: 1 })).toBe("acb|"); // an empty last row stays to fill
  expect(dropped(["a", "bc"], [0, 0], { row: 1 })).toBe("bca");
  expect(dropped(["ab"], [0, 1], "new row")).toBe("a|b");
});

test("adding a new query", () => {
  for (const [start, oneList, want] of [[["a"], false, "a|x"], [["ab"], true, "abx"], [[], false, "x"], [[""], false, "x"]] as const) {
    const r = rows(...start);
    add(r, "x", oneList);
    expect(text(r)).toBe(want);
  }
});
