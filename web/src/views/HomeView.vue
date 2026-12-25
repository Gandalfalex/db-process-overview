<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import PanelCard, { type PanelState } from "../components/PanelCard.vue";
import type { Round } from "../lib/address";
import { Pool } from "../lib/run";
import { boardLinks, boardPath, overviewPath, rangeNav } from "../lib/urls";
import { app, projects } from "../store";
import { useTitle } from "../title";

// The dashboards of every project side by side, so patterns across queries
// show at a glance. The queries run with their defaults.
useTitle(() => "runbook");
const pool = new Pool();
const round = ref<Round>({ n: 0, fresh: false });
const states = reactive<Record<string, PanelState>>({});
const cached = computed(() => Object.values(states).some((s) => s.cached));

const sections = computed(() => projects.value.filter((p) => p.dashboard?.length).map((p) => ({
  p,
  panels: p.dashboard!.flatMap((id) => p.queries.find((q) => q.id === id) ?? []).map((query) => ({ query, range: rangeNav(p, query, {}, "", "", []) })),
  link: boardLinks(p, {}, "", boardPath(p.name), p.queries.map((q) => q.id)),
})));
</script>

<template>
  <header class="qhead home-head">
    <div>
      <h1>Overview</h1>
      <p class="muted">The dashboards of all projects, side by side. Click a project to see all its queries; a linked value opens it there.</p>
    </div>
    <button v-if="cached" type="button" class="refresh" @click="round = { n: round.n + 1, fresh: true }">Refresh all</button>
  </header>
  <section v-for="{ p, panels, link } in sections" :key="p.name" class="dash">
    <h2 class="dash-head">
      <template v-if="p.group?.length"><span class="muted">{{ p.group.join(" / ") }} /</span>&nbsp;</template>
      <RouterLink :to="boardPath(p.name)">{{ p.title || p.name }}</RouterLink>
      <template v-if="app.build">&nbsp;<RouterLink class="action small" :to="overviewPath(p.name)">Arrange</RouterLink></template>
    </h2>
    <div class="board">
      <PanelCard v-for="{ query: q, range } in panels" :key="q.id" :project="p" :query="q" :anchor="`q-${p.name}-${q.id}`" :values="{}" datasource=""
        :link="link" :range="range" :pool="pool" :round="round" @state="states[`${p.name}/${q.id}`] = $event" />
    </div>
  </section>
  <template v-if="!sections.length">
    <div v-if="app.build && !projects.length" class="card">
      <strong>No projects yet.</strong>
      <p class="muted">A project holds the queries for one application and the databases they run on.</p>
      <p><RouterLink class="action" to="/new">Create a project</RouterLink><template v-if="app.settings"> &nbsp;or <RouterLink to="/settings">use a folder that has some</RouterLink></template></p>
    </div>
    <div v-else class="card">
      <strong>No dashboards yet.</strong>
      <p class="muted">List the queries a project should show here in its file, e.g. <code>dashboard: [errors-today, status-today, started-per-hour]</code>. They run with their default parameters.</p>
    </div>
  </template>
</template>
