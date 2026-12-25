import { ref, shallowRef, watch } from "vue";
import { useRoute, useRouter, type LocationQuery } from "vue-router";
import type { Param, Project, Values } from "../types";
import { formValues, withoutEmpty } from "./params";
import { datasourceOf, paramsOf, withValues } from "./urls";

/** Counts up when the same values are to run again; fresh: without cached results. */
export interface Round { n: number; fresh: boolean }

/**
 * A page with a parameter form. What it runs is in the address: values and
 * datasource. The form holds what is typed until submit puts it there.
 */
export function useAddress(project: () => Project | undefined, params: () => Param[]) {
  const route = useRoute(), router = useRouter();
  const path = route.path;
  const values = shallowRef<Values>({});
  const datasource = ref(""); // "" for the default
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

  const typed = ref<Values>({}), typedSource = ref("");
  watch([values, datasource, params], () => {
    typed.value = formValues(params(), values.value);
    typedSource.value = datasource.value || project()?.default_datasource || "";
  }, { immediate: true });
  /** The form as it would go into the address. */
  const entered = () => ({
    values: withoutEmpty(typed.value),
    datasource: typedSource.value === project()?.default_datasource ? "" : typedSource.value,
  });

  /** Runs with what is typed. */
  async function submit() {
    const { values: v, datasource: ds } = entered();
    again = true;
    await router.push(withValues(path, ds ? { ...v, datasource: ds } : v));
    if (again) take(route.query); // the same address: no navigation
  }
  const refresh = () => { round.value = { n: round.value.n + 1, fresh: true }; };

  return { values, datasource, round, typed, typedSource, entered, submit, refresh };
}
