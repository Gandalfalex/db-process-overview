import type { Param, Query, Values } from "../types";

/** Parameter names mean the same in any case, as in Oracle. */
export const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/** A value by parameter name, in any case. */
export function lookup(values: Values, name: string) {
  if (name in values) return values[name];
  for (const [k, v] of Object.entries(values)) if (same(k, name)) return v;
  return "";
}

/** The values that q takes, without empty ones. */
export function ownValues(q: Query, values: Values): Values {
  const out: Values = {};
  for (const p of q.params) {
    const v = lookup(values, p.name);
    if (v !== "") out[p.name] = v;
  }
  return out;
}

/** The required parameters that have no value: q cannot run without them. */
export const missing = (q: Query, values: Values) =>
  q.params.filter((p) => p.required && lookup(values, p.name).trim() === "").map((p) => p.name);

/** The parameters of several queries, by name; required is up to each query. */
export function unionParams(queries: Query[]): Param[] {
  const out: Param[] = [];
  for (const p of queries.flatMap((q) => q.params)) {
    if (!out.some((o) => same(o.name, p.name))) out.push({ ...p, required: false });
  }
  return out;
}

/** What a form starts with: the values given, else the defaults. */
export const formValues = (params: Param[], values: Values): Values =>
  Object.fromEntries(params.map((p) => [p.name, lookup(values, p.name) || (p.default ?? "")]));

export const withoutEmpty = (values: Values): Values =>
  Object.fromEntries(Object.entries(values).map(([k, v]) => [k, String(v ?? "")]).filter(([, v]) => v !== ""));
