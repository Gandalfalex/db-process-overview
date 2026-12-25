import { ref, shallowRef, watch } from "vue";
import { useRoute, useRouter, type LocationQuery } from "vue-router";
import type { Round } from "../components/PanelCard.vue";
import { datasourceOf, paramsOf, withValues, type Values } from "./urls";

/**
 * What a page with a parameter form runs: the values of the address, and
 * the round, which counts up when the same values are to run again.
 */
export function useAddress() {
  const route = useRoute(), router = useRouter();
  const path = route.path;
  const values = shallowRef<Values>({});
  const datasource = ref("");
  const round = shallowRef<Round>({ n: 0, fresh: false });
  let again = false;

  function take(q: LocationQuery) {
    const next = paramsOf(q), ds = datasourceOf(q), fresh = "refresh" in q;
    const changed = ds !== datasource.value || JSON.stringify(next) !== JSON.stringify(values.value);
    if (again || fresh) round.value = { n: round.value.n + 1, fresh };
    else if (changed && round.value.fresh) round.value = { n: round.value.n, fresh: false };
    if (changed) {
      values.value = next;
      datasource.value = ds;
    }
    again = false;
    if (fresh) router.replace({ path, query: { ...q, refresh: undefined }, hash: route.hash }); // a copied address uses the cache again
  }
  take(route.query);
  watch(() => route.query, (q) => { if (route.path === path) take(q); });

  /** Runs with these values: they go into the address. */
  async function go(next: Values, ds: string) {
    again = true;
    await router.push(withValues(path, ds ? { ...next, datasource: ds } : next));
    if (again) take(route.query); // the same address: no navigation
  }
  const refresh = () => { round.value = { n: round.value.n + 1, fresh: true }; };

  return { values, datasource, round, go, refresh };
}
