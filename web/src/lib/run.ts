import { onScopeDispose, ref, shallowRef } from "vue";
import { api, ApiError, message, type RunAnswer } from "../api";
import type { RunResult } from "../types";

/** Lets a few runs of a page go at once; the others wait in order. */
export class Pool {
  private free: number;
  private waiting: (() => void)[] = [];
  constructor(size: number) { this.free = size; }
  async enter() {
    if (this.free > 0) this.free--;
    else await new Promise<void>((go) => this.waiting.push(go));
  }
  leave() {
    const next = this.waiting.shift();
    if (next) next(); // takes over the place
    else this.free++;
  }
}

const PAGE_RUNS = 4;
export const newPool = () => new Pool(PAGE_RUNS);

const sleep = (ms: number) => new Promise((ok) => setTimeout(ok, ms));

/**
 * One panel's run and its result. A newer start, or leaving the page, makes
 * the one before irrelevant: a saved query then still runs to its end on
 * the server, so its result is in the cache; an unsaved one (keep: false)
 * is cancelled.
 */
export function useRun(pool = new Pool(1), { keep = true } = {}) {
  const running = ref(false);
  const slow = ref(false); // running long enough to say so
  const token = ref("");
  const cancelling = ref(false);
  const result = shallowRef<RunResult | null>(null);
  const error = shallowRef<ApiError | null>(null);
  let current = 0;

  function reset() {
    current++;
    running.value = slow.value = cancelling.value = false;
    token.value = "";
    result.value = error.value = null;
  }

  async function start(request: () => Promise<RunAnswer>) {
    const mine = ++current;
    const stale = () => mine !== current;
    running.value = true;
    cancelling.value = false;
    token.value = "";
    // a cached result comes at once: keep the old one until then
    slow.value = !result.value;
    const timer = setTimeout(() => { if (!stale()) slow.value = true; }, 150);
    let res: RunResult | null = null, err: ApiError | null = null;
    await pool.enter();
    try {
      if (stale()) return;
      let a = await request();
      while ("run" in a) {
        if (stale()) {
          if (!keep) api.cancel(a.run).catch(() => {});
          return;
        }
        token.value = a.run;
        await sleep(300); // leaves connections free for other tabs
        if (stale() && keep) return;
        a = await api.result(a.run);
      }
      res = a;
    } catch (e) {
      err = e instanceof ApiError ? e : new ApiError(0, message(e));
    } finally {
      pool.leave();
      clearTimeout(timer);
    }
    if (stale()) return;
    result.value = res;
    error.value = err;
    running.value = slow.value = false;
    token.value = "";
  }

  async function cancel() {
    if (!token.value) return;
    cancelling.value = true;
    await api.cancel(token.value).catch(() => {}); // over already: the result comes
  }

  onScopeDispose(() => current++);
  return { running, slow, token, cancelling, result, error, start, cancel, reset };
}

export type Run = ReturnType<typeof useRun>;
