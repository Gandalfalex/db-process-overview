import type { LocationQuery } from "vue-router";
import type { Link, Project, Query, RunResult } from "../types";
import { dayKey, p2, toTime } from "./time";

// The addresses of the pages. They go into tickets, so they stay as they
// are: /q/{project}/{query}?params runs a query.

const e = encodeURIComponent;

export const boardPath = (p: string) => "/p/" + e(p);
export const pagePath = (p: string, page: string) => `${boardPath(p)}/${e(page)}`;
export const queryPath = (p: string, q: string) => `/q/${e(p)}/${e(q)}`;
export const buildPath = (p: string, q = "") => `/build/${e(p)}` + (q && "/" + e(q));
export const layoutPath = (p: string, page = "") => `/layout/${e(p)}` + (page && "/" + e(page));
export const overviewPath = (p: string) => "/overview/" + e(p);
export const sourcesPath = (p: string) => "/sources/" + e(p);

export type Values = Record<string, string>;

/** Adds values as the query string, sorted, so equal runs have equal addresses. */
export function withValues(path: string, values: Values, hash = "") {
  const s = new URLSearchParams(Object.entries(values).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))).toString();
  return path + (s && "?" + s) + hash;
}

/** The page of a run; the data source is only added when it is not the default. */
export function runPath(p: Project, query: string, params: Values, datasource: string) {
  const values = datasource && datasource !== p.default_datasource ? { ...params, datasource } : params;
  return withValues(queryPath(p.name, query), values);
}

/** The address's values, without the data source and the refresh switch. */
export function paramsOf(q: LocationQuery): Values {
  const out: Values = {};
  for (const [k, v] of Object.entries(q)) {
    if (k !== "datasource" && k !== "refresh") out[k] = (Array.isArray(v) ? v[0] : v) ?? "";
  }
  return out;
}

export function datasourceOf(q: LocationQuery) {
  const v = q.datasource;
  return (Array.isArray(v) ? v[0] : v) ?? "";
}

export type LinkFn = (res: RunResult, link: Link, value: string) => string;

/** Links to the linked query's own page. */
export const queryLinks = (p: Project): LinkFn => (res, link, value) =>
  runPath(p, link.query, { [link.param]: value }, res.datasource);

/**
 * Links that set the parameter on the page and jump to the linked query's
 * panel; the other values stay. base is the page and onPage the queries on
 * it; for a query that is not, the link goes to the project page, which has
 * them all.
 */
export function boardLinks(p: Project, values: Values, datasource: string, base: string, onPage: string[]): LinkFn {
  return (_res, link, value) => {
    const v: Values = datasource ? { datasource } : {};
    for (const [k, old] of Object.entries(values)) {
      if (k.toLowerCase() !== link.param.toLowerCase()) v[k] = old;
    }
    v[link.param] = value;
    return withValues(onPage.includes(link.query) ? base : boardPath(p.name), v, "#q-" + link.query);
  };
}

/** Picking a time range on a query's chart. */
export interface RangeNav {
  pick: (from: number, to: number) => string; // to is exclusive
  picked?: [string, string]; // to show on a chart that does not take the range itself
  clear: string; // "" when no range is set
}

/**
 * Like a link, a picked range sets params on the page; every query there
 * that has them runs again. When none has, it goes to the project page.
 */
export function rangeNav(p: Project, q: Query, values: Values, datasource: string, base: string, onPage: Query[]): RangeNav | undefined {
  const range = q.range;
  if (!range) return undefined;
  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
  const takes = (x: Query) => [range.from, range.to].every((n) => x.params.some((par) => same(par.name, n)));
  const type = p.queries.find(takes)?.params.find((par) => same(par.name, range.from))?.type;
  const rest: Values = datasource ? { datasource } : {};
  const set: Values = {};
  for (const [k, v] of Object.entries(values)) {
    if (same(k, range.from)) set.from = v;
    else if (same(k, range.to)) set.to = v;
    else rest[k] = v;
  }
  const path = onPage.some(takes) ? base : boardPath(p.name);
  // whole minutes and days, so that nothing of what was picked is cut off;
  // a date as "to" means that day is still in
  const minute = (t: number) => { const d = new Date(t); return `${dayKey(t)}T${p2(d.getHours())}:${p2(d.getMinutes())}`; };
  const pick = (from: number, to: number) => withValues(path, type === "date"
    ? { ...rest, [range.from]: dayKey(from), [range.to]: dayKey(to - 1) }
    : { ...rest, [range.from]: minute(from), [range.to]: minute(Math.ceil(to / 60000) * 60000) });
  let picked: [string, string] | undefined;
  if (set.from && set.to && !takes(q)) {
    const to = toTime(set.to);
    picked = [set.from, type === "date" && to != null ? `${dayKey(to)}T23:59:59` : set.to];
  }
  return { pick, picked, clear: set.from || set.to ? withValues(path, rest) : "" };
}

/** Where the query builder goes after saving when a layout editor opened it: only there. */
export const returnTo = (then: unknown) =>
  typeof then === "string" && /^\/(layout|overview)\/[^?#\\]+$/.test(then) ? then : "";
