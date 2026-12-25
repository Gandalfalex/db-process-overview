<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, ApiError, message } from "../api";
import FormError from "../components/FormError.vue";
import { add, drop, MAX_WIDTH, moveBy, rowWidth, tidy, type Place, type Target } from "../lib/layout";
import { boardPath, buildPath, layoutPath, overviewPath, pagePath } from "../lib/urls";
import { useTitle } from "../title";
import type { FileInfo, PanelRef, Query } from "../types";
import { markSaved, markUnsaved, useUnsaved } from "../unsaved";
import NotFound from "./NotFound.vue";

// Arranges a project's queries on a page, in rows of panels drawn as wide
// as they will be, or in one list for the main page (overview).
const props = defineProps<{ project: string; page?: string; overview?: boolean }>();
const route = useRoute(), router = useRouter();
useUnsaved();

const isNew = computed(() => !props.page && !props.overview);
const info = ref<FileInfo | null>(null);
const p = computed(() => info.value!.project);
const fields = reactive({ id: "", title: "", description: "" });
const rows = ref<PanelRef[][]>([]);
const savedTitle = ref("");
const error = ref("");
const lost = ref("");
const titleInput = ref<HTMLInputElement>();
useTitle(() => `${props.overview ? "Arrange the overview" : isNew.value ? "New page" : "Edit page " + props.page} · ${props.project}`);

const here = props.overview ? overviewPath(props.project) : layoutPath(props.project, props.page);
const stash = "layout:" + here; // unsaved work while a new query is built

onMounted(async () => {
  try {
    info.value = await api.file(props.project);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) lost.value = `unknown project ${props.project}`;
    else error.value = message(e);
    return;
  }
  const page = p.value.pages?.find((x) => x.id === props.page);
  if (props.page && !page) {
    lost.value = `project ${props.project} has no page ${props.page}`;
    return;
  }
  if (page) {
    Object.assign(fields, { id: page.id, title: page.title, description: page.description ?? "" });
    savedTitle.value = page.title;
  }
  rows.value = props.overview
    ? [(p.value.dashboard ?? []).map((query) => ({ query, width: 1 }))]
    : (page?.rows ?? []).map((r) => r.map((x) => ({ query: x.query, width: x.width || 1 })));

  // back from "+ New query": the unsaved state, with the new query added
  const added = typeof route.query.add === "string" ? route.query.add : "";
  const kept = sessionStorage.getItem(stash);
  sessionStorage.removeItem(stash);
  if (added && kept) {
    const s = JSON.parse(kept);
    rows.value = s.rows;
    Object.assign(fields, s.fields);
    markUnsaved();
  }
  if (added) {
    if (byId.value.has(added)) {
      add(rows.value, added, !!props.overview);
      markUnsaved();
    }
    history.replaceState(history.state, "", here); // a reload does not add it again
  }
  if (!rows.value.length) rows.value.push([]);
  await nextTick();
  if (isNew.value) titleInput.value?.focus();
});

const byId = computed(() => new Map(p.value.queries.map((q) => [q.id, q])));
const needsValue = (q?: Query) => q?.params.some((x) => x.required && x.default === undefined) ?? false;

function change(f: () => void) {
  f();
  markUnsaved();
}
function addPanel(row: PanelRef[]) {
  const used = new Set(rows.value.flat().map((x) => x.query));
  row.push({ query: p.value.queries.find((q) => !used.has(q.id))?.id ?? "", width: 1 });
}
const intoRow = (row: PanelRef[], i: number, to: PanelRef[], start: boolean) => {
  const moved = row.splice(i, 1);
  if (start) to.unshift(...moved);
  else to.push(...moved);
};

// drag a panel by its grip: onto a panel to go before it, onto a row's
// free space to go to its end, onto "new row" to start one
const from = ref<Place | null>(null);
const over = ref("");
const keyOf = (t: Target) => (t === "new row" ? t : `${t.row}/${t.panel ?? "end"}`);
function dragStart(e: DragEvent, place: Place) {
  e.dataTransfer!.effectAllowed = "move";
  e.dataTransfer!.setData("text/plain", "panel");
  e.dataTransfer!.setDragImage((e.target as Element).closest(".l-cell")!, 20, 20);
  requestAnimationFrame(() => { from.value = place; }); // after the browser took its picture
}
function dragOver(e: DragEvent, to: Target) {
  if (!from.value) return;
  e.preventDefault();
  over.value = keyOf(to);
}
function dropOn(e: DragEvent, to: Target) {
  if (!from.value) return;
  e.preventDefault();
  const place = from.value;
  dragEnd();
  change(() => {
    drop(rows.value, place, to);
    if (!props.overview) rows.value = tidy(rows.value);
  });
}
function dragEnd() {
  from.value = null;
  over.value = "";
}

function newQuery() {
  sessionStorage.setItem(stash, JSON.stringify({ rows: rows.value, fields: isNew.value ? fields : { title: fields.title, description: fields.description } }));
  markSaved(); // kept for the way back
  router.push(`${buildPath(props.project)}?then=${encodeURIComponent(here)}`);
}

async function attempt(step: (rev: string) => Promise<string>) {
  error.value = "";
  try {
    const next = await step(info.value!.rev);
    markSaved();
    router.push(next);
  } catch (e) {
    error.value = message(e);
    if (e instanceof ApiError && e.rev) info.value!.rev = e.rev;
    scrollTo({ top: 0 });
  }
}
const save = () => attempt(async (rev) => {
  const chosen = rows.value.map((r) => r.filter((x) => x.query));
  if (props.overview) {
    await api.saveDashboard(props.project, rev, chosen.flat().map((x) => x.query));
    return "/";
  }
  const { id } = await api.savePage(props.project, props.page ?? "", { rev, ...fields, rows: chosen });
  return pagePath(props.project, id);
});
function remove() {
  if (!confirm(`Delete the page “${savedTitle.value}”? Its queries stay.`)) return;
  attempt(async (rev) => {
    await api.deletePage(props.project, props.page!, rev);
    return boardPath(props.project);
  });
}
const cancelTo = computed(() => (props.overview ? "/" : isNew.value ? boardPath(props.project) : pagePath(props.project, props.page!)));
</script>

<template>
  <NotFound v-if="lost" :what="lost" />
  <template v-else>
    <header v-if="info" class="qhead">
      <p class="crumb"><RouterLink :to="boardPath(p.name)">{{ p.title || p.name }}</RouterLink></p>
      <h1>{{ overview ? "Arrange the overview" : isNew ? "New page" : `Edit page “${savedTitle}”` }}</h1>
      <p v-if="overview" class="muted">The panels of {{ p.title || p.name }} on the main page, in this order. They run with their default parameters.</p>
      <p v-else class="muted">Rows of panels side by side. Width: how many shares of the row a panel takes, up to {{ MAX_WIDTH }} per row.</p>
    </header>
    <FormError :text="error" />
    <form v-if="info" class="form layout-editor" @submit.prevent="save" @input="markUnsaved" @change="markUnsaved">
      <fieldset v-if="!overview"><legend>Page</legend>
        <div class="grid">
          <label class="two">Title<input ref="titleInput" v-model="fields.title" name="title" required></label>
          <label>Id<input v-if="isNew" v-model="fields.id" name="id" pattern="[a-z0-9][a-z0-9_\-]*" placeholder="made from the title"><input v-else :value="fields.id" disabled></label>
          <label class="two">Description<input v-model="fields.description" name="description"></label>
        </div>
      </fieldset>

      <div :class="['l-rows', { dragging: from }]" aria-live="polite" @dragend="dragEnd">
        <div v-for="(row, r) in rows" :key="r" class="l-row">
          <div v-if="!overview" class="l-rowhead">
            <span :class="['l-sum', { over: rowWidth(row) > MAX_WIDTH }]">Row {{ r + 1 }}{{ rowWidth(row) > MAX_WIDTH ? `: widths add up to ${rowWidth(row)}, at most ${MAX_WIDTH}` : "" }}</span>
            <button type="button" class="l-btn" title="Move row up" aria-label="Move row up" :disabled="r === 0" @click="change(() => moveBy(rows, r, -1))">↑</button>
            <button type="button" class="l-btn" title="Move row down" aria-label="Move row down" :disabled="r === rows.length - 1" @click="change(() => moveBy(rows, r, 1))">↓</button>
            <button type="button" class="l-btn" title="Remove row" aria-label="Remove row" @click="change(() => rows.splice(r, 1))">×</button>
          </div>
          <div :class="['l-cells', { drop: over === `${r}/end` }]" @dragover="dragOver($event, { row: r })" @drop="dropOn($event, { row: r })">
            <div v-for="(x, i) in row" :key="i" :class="['l-cell', { drop: over === `${r}/${i}`, dragging: from?.row === r && from?.panel === i }]"
              :style="overview ? undefined : { flexGrow: x.width }"
              @dragover.stop="dragOver($event, { row: r, panel: i })" @drop.stop="dropOn($event, { row: r, panel: i })">
              <div class="l-top">
                <span class="l-grip" draggable="true" title="Drag to move" aria-hidden="true" @dragstart="dragStart($event, { row: r, panel: i })">⠿</span>
                <select v-model="x.query" aria-label="Query">
                  <option v-if="!x.query" value="">choose a query…</option>
                  <option v-for="q in p.queries" :key="q.id" :value="q.id">{{ q.title }} ({{ q.chart }})</option>
                </select>
              </div>
              <p v-if="needsValue(byId.get(x.query))" class="muted l-note">{{ overview ? "needs a value without default: cannot be on the overview" : "shows a form until its value is given" }}</p>
              <div class="l-tools">
                <label v-if="!overview">width <select v-model="x.width"><option v-for="n in MAX_WIDTH" :key="n" :value="n">{{ n }}</option></select></label>
                <button type="button" class="l-btn" title="Move left" aria-label="Move left" :disabled="i === 0" @click="change(() => moveBy(row, i, -1))">←</button>
                <button type="button" class="l-btn" title="Move right" aria-label="Move right" :disabled="i === row.length - 1" @click="change(() => moveBy(row, i, 1))">→</button>
                <template v-if="!overview">
                  <button v-if="r > 0" type="button" class="l-btn" title="Into the row above" aria-label="Into the row above" @click="change(() => intoRow(row, i, rows[r - 1], false))">↥</button>
                  <button v-if="r < rows.length - 1" type="button" class="l-btn" title="Into the row below" aria-label="Into the row below" @click="change(() => intoRow(row, i, rows[r + 1], true))">↧</button>
                </template>
                <button type="button" class="l-btn" title="Remove" aria-label="Remove" @click="change(() => row.splice(i, 1))">×</button>
              </div>
            </div>
            <button type="button" class="l-add" @click="change(() => addPanel(row))">+ Panel</button>
          </div>
        </div>
        <div v-if="!overview" :class="['l-newrow', { drop: over === 'new row' }]" @dragover="dragOver($event, 'new row')" @drop="dropOn($event, 'new row')">Drop here for a new row</div>
      </div>

      <div class="b-actions">
        <button v-if="!overview" type="button" @click="change(() => rows.push([]))">+ Row</button>
        <button type="button" class="link" @click="newQuery">+ New query or chart</button>
      </div>
      <div class="b-actions">
        <button class="main">Save</button>
        <RouterLink :to="cancelTo">Cancel</RouterLink>
        <span class="muted">Saves to {{ info.file }}</span>
        <button v-if="!isNew && !overview" type="button" class="danger" @click="remove">Delete page</button>
      </div>
    </form>
  </template>
</template>
