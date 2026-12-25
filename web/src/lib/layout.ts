import type { PanelRef } from "../types";

// The rows of panels being arranged in the layout editor.

export const MAX_WIDTH = 6; // the widths of a row added up, as on the server

export interface Place { row: number; panel: number }
/** Where a dragged panel goes: before a panel, to a row's end, or into a new row. */
export type Target = { row: number; panel?: number } | "new row";

export const rowWidth = (row: PanelRef[]) => row.reduce((n, p) => n + p.width, 0);

export function moveBy<T>(list: T[], i: number, by: number) {
  list.splice(i + by, 0, ...list.splice(i, 1));
}

export function drop(rows: PanelRef[][], from: Place, to: Target) {
  const [panel] = rows[from.row].splice(from.panel, 1);
  if (to === "new row") rows.push([panel]);
  else {
    let at = to.panel ?? rows[to.row].length;
    if (to.row === from.row && to.panel !== undefined && from.panel < at) at--; // it left a gap before
    rows[to.row].splice(at, 0, panel);
  }
}

/** Without the rows a move emptied; one empty row may stay at the end to fill. */
export const tidy = (rows: PanelRef[][]) => rows.filter((r, i) => r.length || i === rows.length - 1);

/** Adds a new query: in a row of its own, or to the one list there is. */
export function add(rows: PanelRef[][], query: string, oneList: boolean) {
  const panel = { query, width: 1 };
  if (rows.length && (oneList || !rows[0].length)) rows[0].push(panel);
  else rows.push([panel]);
}
