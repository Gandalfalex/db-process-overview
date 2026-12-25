import type { Cell } from "../types";

export type Mode = "light" | "dark";

// Categorical palette in fixed slot order, light and dark steps. The first
// eight were picked by hand; the other 24 were computed to sit as far as
// possible from those and from each other (OKLab distance). Not checked for
// colour blindness: legend and tooltip name every value.
// Colour follows the value, not its rank: a hash of the value picks the slot
// (see colorMap), and anything past 32 shares the neutral "other" grey.
export const PALETTE = {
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
export const OTHER = { light: "#a3a39c", dark: "#6b6b66" };
// Sequential blue ramp for heatmaps, low to high. On dark the low end sits
// near the surface and the high end is light.
export const RAMP = {
  light: ["#e6f0fc", "#9dc8f7", "#519ced", "#2370cd", "#0e3d7e"],
  dark: ["#1b2735", "#1757ac", "#2370cd", "#519ced", "#b6d5f8"],
};

export const key = (v: Cell | undefined) => v ?? "NULL";

export function compareValues(a: string, b: string): number {
  const x = Number(a), y = Number(b);
  if (!Number.isNaN(x) && !Number.isNaN(y)) return x - y;
  return a.localeCompare(b, undefined, { numeric: true });
}

// hash is FNV-1a with a final mix, so that short, similar values (100, 200,
// 300) also differ in the low bits that pick the slot.
export function hash(s: string): number {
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
export function colorMap(values: Cell[], mode: Mode) {
  const pal = PALETTE[mode];
  const order = [...new Set(values.map(key))].sort(compareValues);
  const slots = new Array<string | null>(pal.length).fill(null);
  const clashed: string[] = [];
  for (const v of order) {
    const i = hash(v) % pal.length;
    if (slots[i] == null) slots[i] = v;
    else clashed.push(v);
  }
  for (const v of clashed) {
    const want = hash(v) % pal.length;
    const step = slots.findIndex((_, k) => slots[(want + k) % pal.length] == null);
    if (step < 0) break; // all taken: the rest are grey
    slots[(want + step) % pal.length] = v;
  }
  const m = new Map(order.map((v) => [v, OTHER[mode]]));
  slots.forEach((v, i) => { if (v != null) m.set(v, pal[i]); });
  return { order, color: (v: Cell) => m.get(key(v))! };
}

