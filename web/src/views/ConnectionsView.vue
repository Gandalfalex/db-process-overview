<script setup lang="ts">
import { nextTick, onMounted, ref } from "vue";
import { useRoute } from "vue-router";
import { api } from "../api";
import ConnectionForm from "../components/ConnectionForm.vue";
import FormError from "../components/FormError.vue";
import { useAttempt } from "../lib/attempt";
import { useTitle } from "../title";
import type { Connection } from "../types";

useTitle(() => "Connections");
const route = useRoute();
const list = ref<Connection[] | null>(null);
const saved = ref("");
const { error, attempt } = useAttempt();

const load = () => attempt(async () => { list.value = await api.connections(); });
onMounted(async () => {
  await load();
  error.value ||= history.state?.warning ?? ""; // from a new project
  await nextTick();
  if (route.hash) document.getElementById(route.hash.slice(1))?.scrollIntoView();
});
function done(key: string) {
  saved.value = key;
  load();
}
function failed(text: string) {
  saved.value = "";
  error.value = text;
  scrollTo({ top: 0 });
}
</script>

<template>
  <header class="qhead"><h1>Connections</h1><p class="muted">Stored in the .env file as plain text, readable by your user only. Each project's “Connection test” query shows whether it works.</p></header>
  <FormError :text="error" />
  <p v-if="saved" class="warn" role="status">Saved {{ saved }}.</p>
  <ConnectionForm v-for="c in list" :key="c.key" :connection="c" @saved="done" @failed="failed" />
  <p v-if="list && !list.length" class="muted">No project uses a database yet. <RouterLink to="/new">Create a project</RouterLink> first.</p>
</template>
