<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { api } from "../api";
import DraftEditor from "../components/DraftEditor.vue";
import FormError from "../components/FormError.vue";
import ParamForm from "../components/ParamForm.vue";
import ProjectCrumb from "../components/ProjectCrumb.vue";
import ResultView from "../components/ResultView.vue";
import RunningNote from "../components/RunningNote.vue";
import SqlBlock from "../components/SqlBlock.vue";
import { takeToBuilder } from "../drafts";
import { useAddress } from "../lib/address";
import { missing, same } from "../lib/params";
import { useRun } from "../lib/run";
import { buildPath, queryLinks, queryPath, rangeNav } from "../lib/urls";
import { app, findProject, lost } from "../store";
import { useTitle } from "../title";
import NotFound from "./NotFound.vue";

// A query's own page: the form, and the result when the address carries
// every required value. That makes the address the shareable run.
const props = defineProps<{ project: string; query: string }>();
const router = useRouter();

const p = computed(() => findProject(props.project));
const q = computed(() => p.value?.queries.find((x) => x.id === props.query));
useTitle(() => `${q.value?.title ?? props.query} · ${props.project}`);

const { values, datasource, round, typed, typedSource, entered, submit } = useAddress(() => p.value, () => q.value?.params ?? []);
const saved = useRun();
const drafted = useRun(undefined, { keep: false });
const isDraft = ref(false);
const run = computed(() => (isDraft.value ? drafted : saved));
const result = computed(() => run.value.result.value);
const error = computed(() => run.value.error.value);
const slow = computed(() => run.value.slow.value);
const link = computed(() => queryLinks(p.value!));
const range = computed(() => rangeNav(p.value!, q.value!, values.value, datasource.value, queryPath(props.project, props.query), [q.value!]));

function start(fresh: boolean) {
  isDraft.value = false;
  drafted.reset();
  const { project, query } = props, v = values.value, ds = datasource.value;
  return saved.start(() => api.run(project, query, v, ds, fresh));
}
watch([values, datasource, round], () => {
  if (!q.value) return;
  if (missing(q.value, values.value).length) {
    isDraft.value = false;
    saved.reset();
  } else start(round.value.fresh);
}, { immediate: true });

// problems with a value are shown at its field; one without a field (an
// unknown name in the address) is shown with the result
const fieldErrors = computed(() => error.value?.fields ?? {});
const errorText = computed(() => {
  if (!error.value) return "";
  const names = Object.keys(fieldErrors.value);
  if (!names.length) return error.value.message;
  const known = (n: string) => q.value!.params.some((x) => same(x.name, n));
  return names.filter((n) => !known(n)).sort().map((n) => `${n}: ${fieldErrors.value[n]}`).join("; ");
});

function runDraft(sql: string) {
  isDraft.value = true;
  saved.reset();
  const { project, query } = props, { values: v, datasource: ds } = entered();
  drafted.start(() => api.draft(project, query, sql, v, ds));
}
function toBuilder(sql: string) {
  takeToBuilder(props.project, props.query, sql);
  router.push(buildPath(props.project, props.query));
}
</script>

<template>
  <NotFound v-if="!p || !q" :what="lost(project, query)" />
  <template v-else>
    <header class="qhead">
      <ProjectCrumb :project="p" />
      <h1>{{ q.title }}<template v-if="app.build">&nbsp;<RouterLink class="action small" :to="buildPath(p.name, q.id)">Edit</RouterLink></template></h1>
      <p v-if="q.description" class="muted">{{ q.description }}</p>
    </header>
    <ParamForm v-model:values="typed" v-model:datasource="typedSource" :params="q.params" :errors="fieldErrors"
      :datasources="q.datasource ? [] : p.datasources" label="Run" @run="submit" />

    <p v-if="isDraft" class="warn draft-banner"><strong>Edited — not the saved query.</strong> This run is not shareable and not saved. Copy it as YAML to put it into the project file.</p>
    <SqlBlock :project="p.name" :query="q.id" :ran-with="result?.params" :parts="isDraft ? result?.sql : undefined">
      <DraftEditor v-if="app.edit" :project="p.name" :query="q.id" :yaml="isDraft ? result?.draft_yaml : undefined" :build="app.build"
        @run="runDraft" @build="toBuilder" />
    </SqlBlock>

    <div v-if="slow" class="card"><RunningNote :run="run" :chart="q.chart" /></div>
    <FormError v-else-if="errorText" :text="errorText" :title="error?.refused ? 'Draft refused' : 'Query failed'" />
    <div v-else-if="result" class="card"><ResultView :title="q.title" :result="result" :link="link" :range="range" copy @refresh="start(true)" /></div>
    <p v-else-if="!error && !run.running.value" class="muted">Fill in the parameters and run.</p>
  </template>
</template>
