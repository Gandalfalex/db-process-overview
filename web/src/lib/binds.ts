import { onScopeDispose } from "vue";
import { api } from "../api";
import type { BuildParam, QueryForm } from "../types";

/**
 * Keeps the parameters of a query form in step with the :binds of its SQL.
 * The server reads them: it knows strings and comments.
 */
export function useBinds(form: () => QueryForm) {
  const parked = new Map<string, BuildParam>(); // whose bind is gone for now: they keep their settings
  let timer = 0, asked = 0;

  async function sync() {
    const mine = ++asked;
    let names: string[];
    try {
      names = await api.binds(form().sql);
    } catch {
      return; // saving and previewing say what is wrong
    }
    if (mine !== asked) return;
    const have = new Map(form().params.map((x) => [x.name.toLowerCase(), x]));
    for (const [name, x] of have) if (!names.includes(name)) parked.set(name, x);
    const kept = [...have].filter(([name]) => names.includes(name)).map(([, x]) => x);
    for (const name of names) {
      if (have.has(name)) continue;
      kept.push(parked.get(name) ?? { name, type: "string", label: "", default: "", pattern: "", options: "", test: "", required: false });
      parked.delete(name);
    }
    form().params = kept;
  }
  function syncSoon() {
    clearTimeout(timer);
    timer = window.setTimeout(sync, 250);
  }
  onScopeDispose(() => clearTimeout(timer));
  return { sync, syncSoon };
}
