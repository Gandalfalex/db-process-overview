<script setup lang="ts">
import { computed, reactive } from "vue";
import { useRoute } from "vue-router";
import { firstHit, pageHits, queryHits, type Search } from "../lib/search";
import { boardPath, pagePath, queryPath } from "../lib/urls";
import { projectsOf } from "../store";
import type { Folder } from "../types";

// One folder of the sidebar: its projects, then its folders.
const props = defineProps<{ folder: Folder; search: Search }>();
const route = useRoute();
const current = computed(() => route.params.project as string | undefined);

const projects = computed(() => props.folder.projects.map((p) => {
  const pages = pageHits(p, props.search), queries = queryHits(p, props.search);
  const searching = props.search.length > 0;
  return { p, pages, queries, hidden: searching && !pages.length && !queries.length, open: searching || p.name === current.value };
}));

// folders are open around the current project, or as last clicked; while
// searching, those with hits are
const clicked = reactive<Record<string, boolean>>({});
const folders = computed(() => props.folder.folders.map((f) => {
  const searching = props.search.length > 0;
  const hit = searching && firstHit(f, props.search) !== "";
  const around = !current.value || projectsOf(f).some((p) => p.name === current.value);
  return { f, hidden: searching && !hit, open: searching ? hit : clicked[f.name] ?? around };
}));

const isAt = (path: string) => (route.path === decodeURI(path) || route.path === path ? "page" : undefined);
</script>

<template>
  <section v-for="{ p, pages, queries, hidden, open } in projects" v-show="!hidden" :key="p.name" class="nav-project">
    <h2><RouterLink :to="boardPath(p.name)" :aria-current="isAt(boardPath(p.name))" :title="`All queries of ${p.title || p.name} on one page`">{{ p.title || p.name }}</RouterLink></h2>
    <ul v-if="open">
      <li v-for="pg in pages" :key="'page ' + pg.id" class="nav-page">
        <RouterLink :to="pagePath(p.name, pg.id)" :aria-current="isAt(pagePath(p.name, pg.id))">{{ pg.title }}</RouterLink>
      </li>
      <li v-for="q in queries" :key="q.id">
        <RouterLink :to="queryPath(p.name, q.id)" :aria-current="isAt(queryPath(p.name, q.id))">{{ q.title }}</RouterLink>
      </li>
    </ul>
  </section>
  <details v-for="{ f, hidden, open } in folders" v-show="!hidden" :key="f.name" class="nav-group" :open="open">
    <summary @click.prevent="clicked[f.name] = !open">{{ f.name }}</summary>
    <NavFolder :folder="f" :search="search" />
  </details>
</template>
