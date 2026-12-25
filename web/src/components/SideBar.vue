<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useRouter } from "vue-router";
import { firstHit, type Search } from "../lib/search";
import { app } from "../store";
import { setTheme, theme } from "../theme";
import NavFolder from "./NavFolder.vue";

const router = useRouter();
const text = ref("");
const input = ref<HTMLInputElement>();
const search = computed<Search>(() => text.value.toLowerCase().split(/\s+/).filter(Boolean));
const hit = computed(() => firstHit(app.value.root, search.value));

function open() {
  if (search.value.length && hit.value) router.push(hit.value);
}
function clear() {
  text.value = "";
  input.value?.blur();
}
function focusOnSlash(e: KeyboardEvent) {
  if (e.key !== "/" || (e.target as Element).closest?.("input, textarea, select")) return;
  e.preventDefault();
  input.value?.focus();
}
onMounted(() => document.addEventListener("keydown", focusOnSlash));
onUnmounted(() => document.removeEventListener("keydown", focusOnSlash));
</script>

<template>
  <aside class="nav">
    <div class="nav-top">
      <RouterLink class="brand" to="/">runbook</RouterLink>
      <template v-if="app.desktop">
        <button type="button" class="l-btn" aria-label="Back" title="Back  ⌘[" @click="router.back()">‹</button>
        <button type="button" class="l-btn" aria-label="Forward" title="Forward  ⌘]" @click="router.forward()">›</button>
      </template>
    </div>
    <input ref="input" v-model="text" type="search" class="nav-search" placeholder="Search queries  /"
      aria-label="Search queries in all projects" @keydown.enter="open" @keydown.esc="clear">
    <NavFolder :folder="app.root" :search="search" />
    <p v-if="app.build || app.settings || app.docs" class="nav-build">
      <template v-if="app.build"><RouterLink to="/new">+ New project</RouterLink><RouterLink to="/connections">Connections</RouterLink></template>
      <RouterLink v-if="app.settings" to="/settings">Settings</RouterLink>
      <RouterLink v-if="app.docs" to="/docs">Docs</RouterLink>
    </p>
    <p v-if="search.length && !hit" class="nav-empty muted">No query matches.</p>
    <div class="theme" role="group" aria-label="Theme">
      <button v-for="t in (['auto', 'light', 'dark'] as const)" :key="t" type="button" :aria-pressed="theme === t" @click="setTheme(t)">
        {{ { auto: "Auto", light: "Light", dark: "Dark" }[t] }}
      </button>
    </div>
  </aside>
</template>
