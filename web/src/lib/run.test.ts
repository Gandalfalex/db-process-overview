import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { effectScope } from "vue";
import { api, ApiError, type RunAnswer } from "../api";
import type { RunResult } from "../types";
import { Pool, useRun } from "./run";

const done = (query: string) => ({ query }) as RunResult;
beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });

test("a slow run is asked for until it is done", async () => {
  const result = vi.spyOn(api, "result").mockResolvedValueOnce({ run: "t" }).mockResolvedValueOnce(done("a"));
  const run = effectScope().run(() => useRun())!;
  const end = run.start(async () => ({ run: "t" }));
  expect(run.slow.value).toBe(true);
  await vi.advanceTimersByTimeAsync(1000);
  await end;
  expect(result).toHaveBeenCalledTimes(2);
  expect([run.result.value?.query, run.running.value, run.slow.value]).toEqual(["a", false, false]);
});

test("the answer to an older start is dropped", async () => {
  const run = effectScope().run(() => useRun(new Pool(2)))!;
  let answer!: (a: RunAnswer) => void;
  const first = run.start(() => new Promise((ok) => (answer = ok)));
  await vi.advanceTimersByTimeAsync(0); // on its way
  await run.start(async () => done("new"));
  answer(done("old"));
  await first;
  expect(run.result.value?.query).toBe("new");
});

test("leaving the page cancels only what is not saved", async () => {
  const cancel = vi.spyOn(api, "cancel").mockResolvedValue();
  vi.spyOn(api, "result").mockResolvedValue({ run: "t" });
  for (const keep of [true, false]) {
    const scope = effectScope();
    const run = scope.run(() => useRun(undefined, { keep }))!;
    run.start(async () => ({ run: "t" }));
    await vi.advanceTimersByTimeAsync(100);
    scope.stop();
    await vi.advanceTimersByTimeAsync(1000);
    expect(cancel).toHaveBeenCalledTimes(keep ? 0 : 1);
  }
});

test("an error takes the place of the result", async () => {
  const run = effectScope().run(() => useRun())!;
  await run.start(async () => done("a"));
  await run.start(async () => { throw new ApiError(502, "ORA-00942"); });
  expect([run.result.value, run.error.value?.message]).toEqual([null, "ORA-00942"]);
});

test("a pool runs a few at once, in order", async () => {
  const pool = new Pool(2), log: number[] = [];
  const ends: (() => void)[] = [];
  for (let i = 0; i < 4; i++) pool.enter().then(() => { log.push(i); ends.push(() => pool.leave()); });
  await vi.advanceTimersByTimeAsync(0);
  expect(log).toEqual([0, 1]);
  ends[0]();
  await vi.advanceTimersByTimeAsync(0);
  expect(log).toEqual([0, 1, 2]);
});
