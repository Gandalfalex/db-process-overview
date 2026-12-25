import type { Cell } from "../types";

// Times as the server writes them. Without a zone the wall clock is kept as
// the browser's local time.

const TIME_RE = /^(\d{4}-\d{2}-\d{2})(?:[ T](\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?))?(?: ?([+-]\d{2}:\d{2}|Z))?$/;

/** Reads "2006-01-02 15:04:05[.ffffff][ +02:00]"; null for anything else. */
export function toTime(s: Cell | undefined): number | null {
  if (s == null) return null;
  const m = TIME_RE.exec(s);
  if (!m) return null;
  const t = Date.parse(`${m[1]}T${m[2] || "00:00:00"}${m[3] || ""}`);
  return Number.isNaN(t) ? null : t;
}

/** Whether every non-NULL value is a time. */
export function allTimes(values: Cell[]): boolean {
  let any = false;
  for (const v of values) {
    if (v == null || v === "NULL") continue;
    if (toTime(v) == null) return false;
    any = true;
  }
  return any;
}

export const p2 = (n: number) => String(n).padStart(2, "0");

export const dayKey = (t: number) => {
  const d = new Date(t);
  return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
};

export function fmtTime(t: number | null) {
  if (t == null) return "–";
  const d = new Date(t);
  return `${dayKey(t)} ${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`;
}

/** The day after, also across a clock change. */
export function nextDay(t: number) {
  const d = new Date(t);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime();
}
