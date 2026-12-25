import type { Cell, Chart, ChartType, RunResult } from "../types";
import type { LinkFn } from "./urls";

const NUMERIC = new Set(["NUMBER", "FLOAT", "INTEGER", "BINARY_DOUBLE", "BINARY_FLOAT"]);
export const isNumeric = (type: string) => NUMERIC.has(type);

/** What a chart is drawn from; links holds an address per row. */
export interface ChartData extends Chart {
  y: string[];
  columns: string[];
  rows: Cell[][];
  links?: string[];
  picked?: [string, string]; // the time range picked on the page, to show on this chart
  pickable?: boolean; // dragging over it picks a time range
}

/** How a result is shown: "table" when its chart has nothing to draw. */
export function viewKind(res: RunResult, type: ChartType): string {
  if (!res.rows.length) return "table";
  if (type.type === "stat") return res.columns.some((c) => c.name === res.chart.y?.[0]) ? "stat" : "table";
  return type.type === "kv" || type.drawn ? type.type : "table";
}

export const linkColumn = (res: RunResult) => (res.link ? res.columns.findIndex((c) => c.name === res.link!.column) : -1);

/** The address behind a cell, or "". */
export function cellLink(res: RunResult, link: LinkFn, column: number, value: Cell) {
  return res.link && value !== null && column === linkColumn(res) ? link(res, res.link, value) : "";
}

export function chartData(res: RunResult, link: LinkFn): ChartData {
  const li = linkColumn(res);
  return {
    ...res.chart, y: res.chart.y ?? [], columns: res.columns.map((c) => c.name), rows: res.rows,
    links: li >= 0 ? res.rows.map((r) => cellLink(res, link, li, r[li])) : undefined,
  };
}

export interface Sort { column: number; descending: boolean }

/** Row numbers in the order to show: those with needle in a cell, sorted; NULL last. */
export function visibleRows(res: RunResult, needle: string, sort: Sort | null): number[] {
  const words = needle.toLowerCase();
  let rows = res.rows.map((_, i) => i);
  if (words) rows = rows.filter((i) => res.rows[i].some((v) => (v ?? "NULL").toLowerCase().includes(words)));
  if (!sort) return rows;
  const { column } = sort, dir = sort.descending ? -1 : 1, num = isNumeric(res.columns[column].type);
  const order = new Intl.Collator(undefined, { numeric: true });
  return rows.sort((a, b) => {
    const x = res.rows[a][column], y = res.rows[b][column];
    if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1;
    return dir * (num ? Number(x) - Number(y) : order.compare(x, y));
  });
}

const p2 = (n: number) => String(n).padStart(2, "0");
export function stamp(iso: string) {
  const d = new Date(iso);
  return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`;
}

/** How long ago a result was fetched, roughly. */
export function age(iso: string, now = Date.now()) {
  const s = Math.max(0, (now - Date.parse(iso)) / 1000);
  if (s < 60) return `${Math.floor(s)} s ago`;
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  return "since " + stamp(iso).slice(11, 16);
}

const MARKDOWN_ROWS = 100; // it goes into a ticket

const mdText = (s: string) =>
  s.replace(/[\\|*_`<[]/g, (c) => "\\" + c).replace(/\r\n|\n|\r/g, " ");

/** A result as text for a ticket: query, parameters and rows. */
export function markdown(title: string, res: RunResult): string {
  let out = `**${mdText(title)}** (${res.project}/${res.query}, ${res.datasource}, ${stamp(res.fetched_at)})\n`;
  const names = Object.keys(res.params).sort();
  if (names.length) out += "\n" + names.map((k) => `${mdText(k)} = ${mdText(res.params[k])}`).join(", ") + "\n";
  if (!res.rows.length) return out + "\nNo rows.\n";
  const line = (cells: string[]) => `| ${cells.join(" | ")} |\n`;
  out += "\n" + line(res.columns.map((c) => mdText(c.name))) + line(res.columns.map(() => "---"));
  for (const r of res.rows.slice(0, MARKDOWN_ROWS)) out += line(r.map((v) => (v === null ? "NULL" : mdText(v))));
  if (res.rows.length > MARKDOWN_ROWS) out += `\nFirst ${MARKDOWN_ROWS} of ${res.rows.length} rows.\n`;
  if (res.truncated) out += "\nThe query has more rows than were fetched.\n";
  return out;
}
