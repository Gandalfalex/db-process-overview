<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, ApiError, message } from "../api";
import FormError from "../components/FormError.vue";
import ResultView from "../components/ResultView.vue";
import RunningNote from "../components/RunningNote.vue";
import { draftFor } from "../drafts";
import { useRun } from "../lib/run";
import { boardPath, queryLinks, queryPath, returnTo } from "../lib/urls";
import { app, chartType, findProject } from "../store";
import { useTitle } from "../title";
import type { BuilderInfo, BuildParam, ChartKey } from "../types";
import { markSaved, markUnsaved, useUnsaved } from "../unsaved";
import NotFound from "./NotFound.vue";

// The query builder: a query as a form, with a preview, saved to the
// project's file.
const props = defineProps<{ project: string; query?: string }>();
const route = useRoute(), router = useRouter();
useUnsaved();

const p = computed(() => findProject(props.project));
const q = computed(() => p.value?.queries.find((x) => x.id === props.query));
const isNew = computed(() => !props.query);
const lost = computed(() => (!p.value ? `unknown project ${props.project}` : props.query && !q.value ? `project ${props.project} has no query ${props.query}` : ""));
useTitle(() => `${isNew.value ? "New query" : "Edit " + props.query} · ${props.project}`);
const then = returnTo(route.query.then); // the layout editor that opened this

const info = ref<BuilderInfo | null>(null);
const form = computed(() => info.value!.form);
const error = ref("");
const saving = ref(false);
const savedTitle = ref("");
const titleInput = ref<HTMLInputElement>();

onMounted(async () => {
  const draft = draftFor(props.project, props.query ?? "");
  if (lost.value) return;
  try {
    info.value = await api.builder(props.project, props.query ?? "");
  } catch (e) {
    error.value = message(e);
    return;
  }
  savedTitle.value = form.value.title || form.value.id;
  if (draft !== null && draft !== form.value.sql) {
    form.value.sql = draft;
    markUnsaved();
    syncParams();
  }
});
watch(titleInput, (el) => { if (isNew.value) el?.focus(); });

// --- the parameters follow the :binds of the SQL; the server reads them,
// it knows strings and comments

const parked = new Map<string, BuildParam>(); // whose bind is gone for now: they keep their settings
let timer = 0, asked = 0;
async function syncParams() {
  const mine = ++asked;
  let names: string[];
  try {
    names = await api.binds(form.value.sql);
  } catch {
    return; // saving and previewing say what is wrong
  }
  if (mine !== asked) return;
  const have = form.value.params;
  for (const x of have) if (!names.includes(x.name.toLowerCase())) parked.set(x.name.toLowerCase(), x);
  const kept = have.filter((x) => names.includes(x.name.toLowerCase()));
  for (const name of names) {
    if (kept.some((x) => x.name.toLowerCase() === name)) continue;
    kept.push(parked.get(name) ?? { name, type: "string", label: "", default: "", pattern: "", options: "", test: "", required: false });
    parked.delete(name);
  }
  form.value.params = kept;
}
function sqlChanged() {
  clearTimeout(timer);
  timer = window.setTimeout(syncParams, 250);
}
onUnmounted(() => clearTimeout(timer));

// --- preview and save

const uses = (key: ChartKey) => chartType(form.value.chart).keys.includes(key);
const chart = computed(() => chartType(form.value.chart));
const dateParams = computed(() => [...new Set([...form.value.params, ...p.value!.queries.flatMap((x) => x.params)]
  .filter((x) => x.type === "date" || x.type === "datetime").map((x) => x.name))]);
function addMark() {
  (form.value.marks ??= []).push({ axis: chart.value.marks.at(-1)!, from: "", to: "", label: "" });
  markUnsaved();
}
const run = useRun(undefined, { keep: false });
const { result, error: runError, slow } = run;
const columns = ref<string[]>([]); // of the last preview, to suggest
watch(result, (r) => { if (r) columns.value = r.columns.map((c) => c.name); });
// a refused form is said above it; a failed run where its result would be
const refusal = computed(() => (runError.value?.status === 422 ? runError.value.message : ""));

function preview() {
  error.value = "";
  const f = JSON.parse(JSON.stringify(form.value));
  run.start(() => api.preview(props.project, isNew.value, f));
}
const submit = (e: Event) => (((e as SubmitEvent).submitter as HTMLButtonElement | null)?.value === "save" ? save() : preview());
async function save() {
  error.value = "";
  saving.value = true;
  try {
    const { id } = await api.saveQuery(props.project, props.query ?? "", info.value!.rev, form.value);
    markSaved();
    router.push(then ? `${then}?add=${encodeURIComponent(id)}` : queryPath(props.project, id));
  } catch (e) {
    error.value = message(e);
    if (e instanceof ApiError && e.rev) info.value!.rev = e.rev;
    scrollTo({ top: 0 });
  } finally {
    saving.value = false;
  }
}
watch(refusal, (text) => { if (text) scrollTo({ top: 0 }); });
const cancelTo = computed(() => then || (isNew.value ? boardPath(props.project) : queryPath(props.project, props.query!)));
</script>

<template>
  <NotFound v-if="lost" :what="lost" />
  <template v-else-if="p">
    <header class="qhead">
      <p class="crumb"><RouterLink :to="boardPath(p.name)">{{ p.title || p.name }}</RouterLink></p>
      <h1>{{ isNew ? "New query" : `Edit “${savedTitle || query}”` }}</h1>
    </header>
    <FormError :text="error || refusal" />
    <form v-if="info" class="form builder" @submit.prevent="submit" @input="markUnsaved" @change="markUnsaved"
      @keydown.enter.meta.prevent="preview" @keydown.enter.ctrl.prevent="preview">
      <p v-if="info.comments" class="warn">This query has comments in the YAML file. Saving here drops those inside the query; comments in the SQL and in the rest of the file stay.</p>
      <fieldset><legend>Query</legend>
        <div class="grid">
          <label class="two">Title<input ref="titleInput" v-model="form.title" name="title"></label>
          <label>Id<input v-if="isNew" v-model="form.id" name="id" pattern="[a-z0-9][a-z0-9_\-]*" placeholder="made from the title"><input v-else :value="form.id" disabled></label>
          <label>Data source<select v-model="form.datasource"><option value="">project default ({{ p.default_datasource }})</option><option v-for="d in p.datasources" :key="d" :value="d">always {{ d }}</option></select></label>
          <label class="two">Description<input v-model="form.description"></label>
        </div>
        <label class="spaced">SQL: one SELECT or WITH; write :name for a parameter<textarea v-model="form.sql" name="sql" rows="12" spellcheck="false" @input="sqlChanged"></textarea></label>
      </fieldset>
      <fieldset><legend>Parameters</legend>
        <p v-if="!form.params.length" class="muted">None. Write for example <code>WHERE order_id = :order_id</code> in the SQL and the parameter appears here.</p>
        <div v-for="x in form.params" :key="x.name" class="b-param">
          <span class="b-name">:{{ x.name }}</span>
          <label>Type<select v-model="x.type"><option v-for="t in info.param_types" :key="t">{{ t }}</option></select></label>
          <label>Must be filled<select v-model="x.required"><option :value="false">no</option><option :value="true">yes</option></select></label>
          <label>Default<input v-model="x.default"></label>
          <label>Label<input v-model="x.label"></label>
          <label>Choices<input v-model="x.options" placeholder="a, b, c"></label>
          <label>Pattern<input v-model="x.pattern" placeholder="[0-9]+" spellcheck="false"></label>
          <label>Test value<input v-model="x.test" title="Only for the preview, not saved"></label>
        </div>
      </fieldset>
      <fieldset><legend>Show as</legend>
        <datalist id="dates"><option v-for="d in dateParams" :key="d">{{ d }}</option></datalist>
        <datalist id="cols"><option v-for="c in columns" :key="c">{{ c }}</option></datalist>
        <div class="grid">
          <label>Chart<select v-model="form.chart" name="chart"><option v-for="c in app.charts" :key="c.type">{{ c.type }}</option></select></label>
          <label v-if="uses('x')">x column<input v-model="form.x" list="cols" placeholder="automatic"></label>
          <label v-if="uses('x_end')">End column<input v-model="form.x_end" list="cols" placeholder="next row's x"></label>
          <label v-if="uses('y')">y column(s)<input v-model="form.y" list="cols" :placeholder="form.chart === 'candlestick' ? 'OPEN, HIGH, LOW, CLOSE' : 'automatic; several: A, B'"></label>
          <label v-if="uses('color')">Colour by<input v-model="form.color" list="cols"></label>
          <label v-if="uses('value')">Value column<input v-model="form.value" list="cols" :placeholder="form.chart === 'gauge' ? 'scale ends at 100' : 'automatic'"></label>
          <label v-if="uses('line')">Line over the bars<input v-model="form.line" list="cols" placeholder="several: A, B"></label>
        </div>
        <template v-if="chart.marks.length">
          <p class="b-sub">Lines and bands</p>
          <div v-for="(m, i) in form.marks" v-show="chart.marks.includes(m.axis)" :key="i" class="b-mark">
            <label>Across<select v-model="m.axis"><option v-for="a in chart.marks" :key="a" :value="a">{{ a === "y" ? "y: a value" : "x: a time or category" }}</option></select></label>
            <label>At, or from<input v-model="m.from" :placeholder="m.axis === 'y' ? '60' : '2026-01-31 14:00'"></label>
            <label>To (makes a band)<input v-model="m.to"></label>
            <label>Label<input v-model="m.label" :placeholder="m.axis === 'y' ? 'SLA' : 'outage'"></label>
            <button type="button" class="l-btn" title="Remove" aria-label="Remove line or band" @click="form.marks!.splice(i, 1); markUnsaved()">×</button>
          </div>
          <p><button type="button" class="link" @click="addMark">+ Line or band</button></p>
        </template>
        <p class="note">After a preview the column fields suggest the columns of the result.</p>
        <label class="check"><input v-model="form.dashboard" type="checkbox">Show on the overview page</label>
      </fieldset>
      <fieldset><legend>Link and limits</legend>
        <div class="grid">
          <label>Clicking this column<input v-model="form.link_column" list="cols"></label>
          <label>opens query<select v-model="form.link_query"><option value=""></option><option v-for="o in p.queries" :key="o.id">{{ o.id }}</option></select></label>
          <label>and fills its parameter<input v-model="form.link_param" placeholder="automatic if only one"></label>
          <template v-if="chart.range">
            <label>Dragging sets start<input v-model="form.range_from" list="dates" placeholder="t_from" title="The date parameter that gets the start of the time range picked on the chart"></label>
            <label>and end parameter<input v-model="form.range_to" list="dates" placeholder="t_to"></label>
          </template>
          <label>Row limit<input v-model="form.max_rows" inputmode="numeric" placeholder="data source's"></label>
          <label>Keep result for<input v-model="form.cache" placeholder="2m"></label>
        </div>
      </fieldset>
      <div class="b-actions">
        <!-- first, so that Enter in a field previews -->
        <button title="Cmd+Enter" :class="{ busy: run.running.value }">Preview</button>
        <button class="main" value="save" :class="{ busy: saving }" :disabled="saving">Save</button>
        <RouterLink :to="cancelTo">Cancel</RouterLink>
        <span v-if="then" class="muted">After saving, back to the layout with this query added.</span>
        <span class="muted">Saves to {{ info.file }}</span>
      </div>
    </form>
    <template v-if="slow || result || (runError && !refusal)">
      <h2>Preview</h2>
      <div v-if="slow" class="card"><RunningNote :run="run" :chart="form.chart" /></div>
      <div v-else-if="runError" class="card error"><strong>Query failed</strong><pre>{{ runError.message }}</pre></div>
      <div v-else-if="result" class="card result"><ResultView :title="form.title" :result="result" :link="queryLinks(p)" @refresh="preview" /></div>
    </template>
  </template>
</template>
