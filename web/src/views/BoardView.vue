<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import PanelCard, { type PanelState } from "../components/PanelCard.vue";
import ParamForm from "../components/ParamForm.vue";
import { formValues, ownValues, unionParams, withoutEmpty } from "../lib/params";
import { useAddress } from "../lib/round";
import { newPool } from "../lib/run";
import { rangeNav, boardLinks, boardPath, buildPath, layoutPath, pagePath, sourcesPath } from "../lib/urls";
import { app, findProject } from "../store";
import { useTitle } from "../title";
import type { Query } from "../types";
import NotFound from "./NotFound.vue";

// Every query of a project on one page, or those of a page defined in its
// file, in rows. One form holds the values of all queries (same name, same
// field); every query whose required values are given runs. Links in a
// result set that value on this page, so following an order number fills
// the panels that need it.
const props = defineProps<{ project: string; page?: string }>();

const p = computed(() => findProject(props.project));
const pg = computed(() => p.value?.pages?.find((x) => x.id === props.page));
const name = computed(() => p.value?.title || props.project);
const lost = computed(() => (!p.value ? `unknown project ${props.project}` : props.page && !pg.value ? `project ${props.project} has no page ${props.page}` : ""));
useTitle(() => (pg.value ? `${pg.value.title} · ${name.value}` : `${name.value} · all queries`));

const byId = computed(() => new Map(p.value?.queries.map((q) => [q.id, q])));
const rows = computed(() => pg.value?.rows.map((row) => ({
  columns: row.reduce((n, r) => n + r.width, 0),
  cells: row.flatMap((r) => { const q = byId.value.get(r.query); return q ? [{ q, width: r.width }] : []; }),
})));
const queries = computed<Query[]>(() => rows.value?.flatMap((r) => r.cells.map((c) => c.q)) ?? p.value?.queries ?? []);
const params = computed(() => unionParams(queries.value));

const { values, datasource, round, go, refresh } = useAddress();
const pool = newPool();
const base = computed(() => (props.page ? pagePath(props.project, props.page) : boardPath(props.project)));
const link = computed(() => boardLinks(p.value!, values.value, datasource.value, base.value, queries.value.map((q) => q.id)));

const states = reactive<Record<string, PanelState>>({});
const cached = computed(() => Object.values(states).some((s) => s.cached));
const errors = computed(() => Object.assign({}, ...Object.values(states).map((s) => s.fields)) as Record<string, string>);

const typed = ref({});
const typedSource = ref("");
watch([values, datasource, params], () => {
  typed.value = formValues(params.value, values.value);
  typedSource.value = datasource.value || p.value?.default_datasource || "";
}, { immediate: true });
const submit = () => go(withoutEmpty(typed.value), typedSource.value === p.value!.default_datasource ? "" : typedSource.value);

const panel = (q: Query) => ({
  project: p.value!, query: q, anchor: "q-" + q.id, values: ownValues(q, values.value), datasource: datasource.value,
  link: link.value, range: rangeNav(p.value!, q, values.value, datasource.value, base.value, queries.value), pool, round: round.value, onState: (s: PanelState) => { states[q.id] = s; },
});
</script>

<template>
  <NotFound v-if="lost" :what="lost" />
  <template v-else-if="p">
    <header class="qhead home-head">
      <div>
        <p class="crumb"><template v-if="p.group?.length">{{ p.group.join(" / ") }} / </template><RouterLink v-if="pg" :to="boardPath(p.name)">{{ name }}</RouterLink></p>
        <template v-if="pg">
          <h1>{{ pg.title }}</h1>
          <p v-if="pg.description" class="muted">{{ pg.description }}</p>
        </template>
        <template v-else>
          <h1>{{ name }}</h1>
          <p class="muted">All queries on one page. Clicking a linked value (an order number) fills it in here and jumps to the query that needs it.</p>
          <p v-if="p.pages?.length" class="page-links">Pages: <template v-for="(x, i) in p.pages" :key="x.id">{{ i ? " · " : "" }}<RouterLink :to="pagePath(p.name, x.id)">{{ x.title }}</RouterLink></template></p>
        </template>
      </div>
      <template v-if="app.build">
        <RouterLink v-if="pg" class="refresh" :to="layoutPath(p.name, pg.id)">Edit page</RouterLink>
        <RouterLink v-else class="refresh" :to="layoutPath(p.name)">+ New page</RouterLink>
        <RouterLink class="refresh" :to="buildPath(p.name)">+ New query</RouterLink>
        <RouterLink v-if="!pg" class="refresh" :to="sourcesPath(p.name)">Data sources</RouterLink>
      </template>
      <button v-if="cached" type="button" class="refresh" @click="refresh">Refresh all</button>
    </header>
    <ParamForm v-if="params.length || p.datasources.length > 1" v-model:values="typed" v-model:datasource="typedSource"
      :params="params" :errors="errors" :datasources="p.datasources" label="Run all" @run="submit" />
    <template v-if="rows">
      <div v-for="(row, i) in rows" :key="i" class="layout-row" :style="{ gridTemplateColumns: `repeat(${row.columns}, minmax(0, 1fr))` }">
        <div v-for="c in row.cells" :key="c.q.id" class="layout-cell" :style="{ gridColumn: `span ${c.width}` }"><PanelCard v-bind="panel(c.q)" /></div>
      </div>
    </template>
    <div v-else class="board"><PanelCard v-for="q in queries" :key="q.id" v-bind="panel(q)" /></div>
  </template>
</template>
