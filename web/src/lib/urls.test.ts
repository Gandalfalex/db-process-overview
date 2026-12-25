import { expect, test } from "vitest";
import type { Project, Query, RunResult } from "../types";
import { boardLinks, paramsOf, queryLinks, rangeNav, returnTo, runPath } from "./urls";

const p = { name: "shop", default_datasource: "prod" } as Project;
const link = { column: "REF_ID", query: "transfer-prot", param: "order_id" };
const res = (datasource: string) => ({ datasource }) as RunResult;

test("the address of a run is stable", () => {
  expect(runPath(p, "stuck", { z: "1", a: "x y&" }, "prod")).toBe("/q/shop/stuck?a=x+y%26&z=1");
  expect(runPath(p, "stuck", { hours: "4" }, "test")).toBe("/q/shop/stuck?datasource=test&hours=4");
  expect(runPath(p, "stuck", {}, "")).toBe("/q/shop/stuck");
});

test("a query's links keep the data source it ran on", () => {
  expect(queryLinks(p)(res("test"), link, "42")).toBe("/q/shop/transfer-prot?datasource=test&order_id=42");
});

test("a page's links stay on the page and keep the other values", () => {
  const values = { hours: "4", ORDER_ID: "1" };
  expect(boardLinks(p, values, "", "/p/shop/stuck-orders", ["transfer-prot"])(res("prod"), link, "42"))
    .toBe("/p/shop/stuck-orders?hours=4&order_id=42#q-transfer-prot");
  // a query that is not on the page is on the project page
  expect(boardLinks(p, values, "test", "/p/shop/stuck-orders", ["stuck"])(res("test"), link, "42"))
    .toBe("/p/shop?datasource=test&hours=4&order_id=42#q-transfer-prot");
});

test("the data source and the refresh switch are no parameters", () => {
  expect(paramsOf({ hours: "4", datasource: "test", refresh: "1", x: null, y: ["1", "2"] })).toEqual({ hours: "4", x: "", y: "1" });
});

test("the builder only returns to a layout editor", () => {
  expect(returnTo("/layout/shop/stuck-orders")).toBe("/layout/shop/stuck-orders");
  expect(returnTo("/overview/shop")).toBe("/overview/shop");
  for (const bad of ["https://evil.example/", "//evil.example/layout/", "/q/shop/stuck", "/layout/shop?x=1", undefined]) expect(returnTo(bad)).toBe("");
});

const param = (name: string, type: string) => ({ name, type });
const overview = { id: "overview", params: [], range: { from: "t_from", to: "t_to" } } as unknown as Query;
const table = (type: string) => ({ id: "table", params: [param("t_from", type), param("t_to", type)] }) as unknown as Query;
const t = (s: string) => new Date(s).getTime();

test("a picked range sets both params and keeps the rest", () => {
  const q = table("datetime"), shop = { ...p, queries: [overview, q] } as Project;
  const nav = rangeNav(shop, overview, { hours: "4", T_FROM: "2026-01-01T00:00", t_to: "2026-01-02T00:00" }, "test", "/p/shop/window", [overview, q])!;
  expect(nav.pick(t("2026-01-05T08:00:30"), t("2026-01-05T09:00:30")))
    .toBe("/p/shop/window?datasource=test&hours=4&t_from=2026-01-05T08%3A00&t_to=2026-01-05T09%3A01");
  expect(nav.clear).toBe("/p/shop/window?datasource=test&hours=4");
  expect(nav.picked).toEqual(["2026-01-01T00:00", "2026-01-02T00:00"]);
});

test("dates include the last day; without a taker on the page it goes to the project page", () => {
  const q = table("date"), shop = { ...p, queries: [overview, q] } as Project;
  const nav = rangeNav(shop, overview, {}, "", "/q/shop/overview", [overview])!;
  expect(nav.pick(t("2026-01-05T00:00"), t("2026-01-07T00:00"))).toBe("/p/shop?t_from=2026-01-05&t_to=2026-01-06");
  expect([nav.clear, nav.picked]).toEqual(["", undefined]);
  expect(rangeNav(shop, q, {}, "", "", [])).toBeUndefined();
});
