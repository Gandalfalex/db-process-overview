<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { api } from "../api";
import type { Round } from "../lib/address";
import { missing } from "../lib/params";
import { useRun, type Pool } from "../lib/run";
import { viewKind } from "../lib/result";
import { runPath, type LinkFn, type RangeNav } from "../lib/urls";
import { chartType } from "../store";
import type { Project, Query, Values } from "../types";
import ResultView from "./ResultView.vue";
import RunningNote from "./RunningNote.vue";
import SqlBlock from "./SqlBlock.vue";

// One query among others on a page. It runs when its required values are
// there, and again when they or the round change.
export interface PanelState { cached: boolean; fields: Record<string, string> }

const props = defineProps<{
  project: Project;
  query: Query;
  anchor: string;
  values: Values; // its own, without empty ones
  datasource: string; // asked for on the page; "" for the default
  link: LinkFn;
  range?: RangeNav;
  pool: Pool;
  round: Round;
}>();
const emit = defineEmits<{ state: [PanelState] }>();

const route = useRoute();
const card = ref<HTMLElement>();
const run = useRun(props.pool);
const { result, error, slow } = run;

const datasource = computed(() => props.query.datasource || props.datasource); // pinned, or the page's
const needs = computed(() => missing(props.query, props.values));
const isTarget = computed(() => route.hash === "#" + props.anchor);

function start(fresh: boolean) {
  const { project, query, values } = props;
  return run.start(() => api.run(project.name, query.id, values, datasource.value, fresh));
}

let round = -1;
watch(() => JSON.stringify([props.query.id, props.values, datasource.value, props.round.n]), async () => {
  const fresh = props.round.fresh && props.round.n !== round;
  round = props.round.n;
  if (needs.value.length) {
    run.reset();
    return;
  }
  await start(fresh);
  // the panels above grew meanwhile
  await nextTick();
  if (isTarget.value && !run.running.value) card.value?.scrollIntoView();
}, { immediate: true });

watch([result, error], () => emit("state", { cached: result.value?.cached ?? false, fields: error.value?.fields ?? {} }));

const wide = computed(() => {
  if (!result.value) return chartType(props.query.chart).wide;
  const kind = viewKind(result.value);
  return chartType(kind).wide || (kind === "table" && result.value.columns.length > 4);
});
</script>

<template>
  <section :id="anchor" ref="card" :class="['card', 'panel', { span: wide, target: isTarget }]">
    <header class="panel-head">
      <h2>{{ query.title }}</h2>
      <span class="muted">{{ query.chart }}</span>
      <RouterLink class="open" :to="runPath(project, query.id, values, datasource)">Open ↗</RouterLink>
    </header>
    <p v-if="needs.length" class="muted needs">Needs <template v-for="(m, i) in needs" :key="m">{{ i ? ", " : "" }}<strong>{{ m }}</strong></template>: enter it above, or click a linked value in another panel.</p>
    <RunningNote v-else-if="slow" :run="run" :chart="query.chart" />
    <div v-else-if="error" class="error inline"><pre>{{ error.message }}</pre></div>
    <ResultView v-else-if="result" :title="query.title" :result="result" :link="link" :range="range" @refresh="start(true)" />
    <SqlBlock :project="project.name" :query="query.id" :ran-with="result?.params" />
  </section>
</template>
