<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { api } from "../api";
import CopyButton from "../components/CopyButton.vue";
import ParamForm from "../components/ParamForm.vue";
import ResultView from "../components/ResultView.vue";
import RunningNote from "../components/RunningNote.vue";
import SqlBlock from "../components/SqlBlock.vue";
import { takeToBuilder } from "../drafts";
import { formValues, missing, withoutEmpty } from "../lib/params";
import { useAddress } from "../lib/round";
import { useRun } from "../lib/run";
import { boardPath, buildPath, queryLinks, queryPath, rangeNav } from "../lib/urls";
import { app, findProject } from "../store";
import { useTitle } from "../title";
import NotFound from "./NotFound.vue";

// A query's own page: the form, and the result when the address carries
// every required value. That makes the address the shareable run.
const props = defineProps<{ project: string; query: string }>();
const router = useRouter();

const p = computed(() => findProject(props.project));
const q = computed(() => p.value?.queries.find((x) => x.id === props.query));
const lost = computed(() => (!p.value ? `unknown project ${props.project}` : `project ${props.project} has no query ${props.query}`));
useTitle(() => `${q.value?.title ?? props.query} · ${props.project}`);

const { values, datasource, round, go } = useAddress();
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

const typed = ref<Record<string, string>>({});
const typedSource = ref("");
watch([values, datasource], () => {
  typed.value = formValues(q.value?.params ?? [], values.value);
  typedSource.value = datasource.value || q.value?.datasource || p.value?.default_datasource || "";
}, { immediate: true });
const chosenSource = () => (q.value!.datasource || typedSource.value === p.value!.default_datasource ? "" : typedSource.value);
const submit = () => go(withoutEmpty(typed.value), chosenSource());

// problems with a value are shown at its field; one without a field (an
// unknown name in the address) is shown with the result
const fieldErrors = computed(() => error.value?.fields ?? {});
const errorText = computed(() => {
  if (!error.value) return "";
  const names = Object.keys(fieldErrors.value);
  if (!names.length) return error.value.message;
  const known = (n: string) => q.value!.params.some((x) => x.name.toLowerCase() === n.toLowerCase());
  return names.filter((n) => !known(n)).sort().map((n) => `${n}: ${fieldErrors.value[n]}`).join("; ");
});

// --- the draft editor

const sql = ref("");
const savedSql = ref("");
const editing = ref(false);
async function openEditor(open: boolean) {
  editing.value = open;
  if (!open || savedSql.value) return;
  savedSql.value = (await api.sql(props.project, props.query)).sql;
  sql.value ||= savedSql.value;
}
function runDraft() {
  isDraft.value = true;
  saved.reset();
  const { project, query } = props, text = sql.value, v = withoutEmpty(typed.value), ds = chosenSource();
  drafted.start(() => api.draft(project, query, text, v, ds));
}
function toBuilder() {
  takeToBuilder(props.project, props.query, sql.value);
  router.push(buildPath(props.project, props.query));
}
</script>

<template>
  <NotFound v-if="!p || !q" :what="lost" />
  <template v-else>
    <header class="qhead">
      <p class="crumb"><template v-if="p.group?.length">{{ p.group.join(" / ") }} / </template><RouterLink :to="boardPath(p.name)">{{ p.title || p.name }}</RouterLink></p>
      <h1>{{ q.title }}<template v-if="app.build">&nbsp;<RouterLink class="action small" :to="buildPath(p.name, q.id)">Edit</RouterLink></template></h1>
      <p v-if="q.description" class="muted">{{ q.description }}</p>
    </header>
    <ParamForm v-model:values="typed" v-model:datasource="typedSource" :params="q.params" :errors="fieldErrors"
      :datasources="q.datasource ? [] : p.datasources" label="Run" @run="submit" />

    <p v-if="isDraft" class="warn draft-banner"><strong>Edited — not the saved query.</strong> This run is not shareable and not saved. Copy it as YAML to put it into the project file.</p>
    <SqlBlock :project="p.name" :query="q.id" :ran-with="result?.params" :parts="isDraft ? result?.sql : undefined">
      <details v-if="app.edit" class="edit" :open="editing" @toggle="openEditor(($event.target as HTMLDetailsElement).open)">
        <summary>Edit and run as draft</summary>
        <form class="draft-form" @submit.prevent="runDraft">
          <textarea v-model="sql" name="sql" rows="10" spellcheck="false" aria-label="SQL to run as a draft"></textarea>
          <div class="draft-actions">
            <button type="submit">Run draft</button>
            <button v-if="app.build" type="button" class="link" @click="toBuilder">Open in builder to save</button>
            <button type="button" class="link" @click="sql = savedSql">Reset to saved</button>
            <CopyButton v-if="isDraft && result?.draft_yaml" :text="() => result!.draft_yaml!">Copy as YAML</CopyButton>
            <span class="muted">Runs once with the parameters above. Same rules as saved queries: one SELECT/WITH, read-only, only this query's params. Not saved; logged.</span>
          </div>
        </form>
      </details>
    </SqlBlock>

    <div v-if="slow" class="card"><RunningNote :run="run" :chart="q.chart" /></div>
    <div v-else-if="errorText" class="card error"><strong>{{ error?.refused ? "Draft refused" : "Query failed" }}</strong><pre>{{ errorText }}</pre></div>
    <div v-else-if="result" id="result" class="card result"><ResultView :title="q.title" :result="result" :link="link" :range="range" copy @refresh="start(true)" /></div>
    <p v-else-if="!error && !run.running.value" class="muted">Fill in the parameters and run.</p>
  </template>
</template>
