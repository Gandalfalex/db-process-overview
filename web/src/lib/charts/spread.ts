import { extent } from "./numbers";

/**
 * Places the nodes of a graph in a box: connected ones near each other, the
 * rest apart (Fruchterman-Reingold). Starts from a circle, without chance,
 * so the same rows always give the same picture; the result is stretched to
 * fill the box, so nothing is cut off.
 */
export function spread(names: string[], edges: { source: string; target: string }[], width: number, height: number): [number, number][] {
  const n = names.length, index = new Map(names.map((name, i) => [name, i]));
  const at = names.map((_, i): [number, number] => [Math.cos((2 * Math.PI * i) / n), Math.sin((2 * Math.PI * i) / n)]);
  const links = edges.map((e) => [index.get(e.source)!, index.get(e.target)!]).filter(([a, b]) => a !== b);
  const ideal = 1.6 / Math.sqrt(n || 1);
  const rounds = Math.min(300, Math.floor(4e7 / (n * n || 1))); // a round looks at every pair: a huge graph stays a circle
  for (let r = 0; r < rounds; r++) {
    const move = at.map((): [number, number] => [0, 0]);
    const push = (a: number, b: number, force: (dist: number) => number) => {
      const dx = at[a][0] - at[b][0], dy = at[a][1] - at[b][1], dist = Math.max(0.01, Math.hypot(dx, dy)), f = force(dist) / dist;
      move[a][0] += dx * f; move[a][1] += dy * f;
      move[b][0] -= dx * f; move[b][1] -= dy * f;
    };
    for (let a = 0; a < n; a++) for (let b = a + 1; b < n; b++) push(a, b, (d) => (ideal * ideal) / d);
    for (const [a, b] of links) push(a, b, (d) => -(d * d) / ideal);
    const most = 0.15 * (1 - r / rounds); // smaller and smaller steps
    at.forEach((p, i) => {
      const [x, y] = move[i], len = Math.hypot(x, y) || 1, step = Math.min(len, most);
      // a slight pull to the middle keeps separate parts together
      p[0] = (p[0] + (x / len) * step) * 0.995;
      p[1] = (p[1] + (y / len) * step) * 0.995;
    });
  }
  const fit = (k: 0 | 1, size: number) => {
    const [lo, hi] = extent(at.map((p) => p[k])), span = hi - lo;
    for (const p of at) p[k] = span > 1e-6 ? ((p[k] - lo) / span) * size : size / 2;
  };
  fit(0, width);
  fit(1, height);
  return at;
}
