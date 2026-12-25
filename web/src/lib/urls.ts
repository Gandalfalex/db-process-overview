import type { LocationQuery } from "vue-router";
import type { Link, Project, Query, RunResult, Values } from "../types";
import { lookup, same } from "./params";
import { dayKey, hhmm, toTime } from "./time";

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

const first = (v: LocationQuery[string]) => (Array.isArray(v) ? v[0] : v) ?? "";
export const datasourceOf = (q: LocationQuery) => first(q.datasource);

/** The address's values, without the data source and the refresh switch. */
export const paramsOf = ({ datasource: _, refresh: __, ...rest }: LocationQuery): Values =>
  Object.fromEntries(Object.entries(rest).map(([k, v]) => [k, first(v)]));

/** What stays in the address when the named parameters are set anew. */
const others = (values: Values, datasource: string, ...names: string[]): Values => ({
  ...(datasource && { datasource }),
  ...Object.fromEntries(Object.entries(values).filter(([k]) => !names.some((n) => same(k, n)))),
});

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
  return (_res, link, value) => withValues(onPage.includes(link.query) ? base : boardPath(p.name),
    { ...others(values, datasource, link.param), [link.param]: value }, "#q-" + link.query);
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
  const takes = (x: Query) => [range.from, range.to].every((n) => x.params.some((par) => same(par.name, n)));
  const type = p.queries.find(takes)?.params.find((par) => same(par.name, range.from))?.type;
  const rest = others(values, datasource, range.from, range.to);
  const from = lookup(values, range.from), to = lookup(values, range.to);
  const path = onPage.some(takes) ? base : boardPath(p.name);
  // whole minutes and days, so that nothing of what was picked is cut off;
  // a date as "to" means that day is still in
  const minute = (t: number) => `${dayKey(t)}T${hhmm(t)}`;
  const pick = (a: number, b: number) => withValues(path, type === "date"
    ? { ...rest, [range.from]: dayKey(a), [range.to]: dayKey(b - 1) }
    : { ...rest, [range.from]: minute(a), [range.to]: minute(Math.ceil(b / 60000) * 60000) });
  let picked: [string, string] | undefined;
  if (from && to && !takes(q)) {
    const day = type === "date" ? toTime(to) : null;
    picked = [from, day == null ? to : `${dayKey(day)}T23:59:59`];
  }
  return { pick, picked, clear: from || to ? withValues(path, rest) : "" };
}

/** Where the query builder goes after saving when a layout editor opened it: only there. */
export const returnTo = (then: unknown) =>
  typeof then === "string" && /^\/(layout|overview)\/[^?#\\]+$/.test(then) ? then : "";
