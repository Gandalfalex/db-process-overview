import { expect, test } from "vitest";
import type { Query } from "../types";
import { formValues, missing, ownValues, unionParams, withoutEmpty } from "./params";

const protocol = { id: "transfer-prot", params: [{ name: "order_id", type: "string", required: true }] } as Query;
const stuck = { id: "stuck", params: [{ name: "hours", type: "int", default: "2" }] } as Query;

test("values are found in any case", () => {
  expect(ownValues(protocol, { ORDER_ID: "42", hours: "4" })).toEqual({ order_id: "42" });
  expect(missing(protocol, { Order_Id: "42" })).toEqual([]);
});

test("empty values count as not given", () => {
  expect(missing(protocol, { order_id: "  " })).toEqual(["order_id"]);
  expect(ownValues(stuck, { hours: "" })).toEqual({});
  expect(withoutEmpty({ a: "", b: "1", c: 3 as never })).toEqual({ b: "1", c: "3" });
});

test("a page has one field per name, none of them required", () => {
  const params = unionParams([protocol, stuck, { ...stuck, params: [{ name: "HOURS", type: "int", default: "24" }] }]);
  expect(params.map((p) => [p.name, p.required])).toEqual([["order_id", false], ["hours", false]]);
  expect(formValues(params, { order_id: "42" })).toEqual({ order_id: "42", hours: "2" });
});
