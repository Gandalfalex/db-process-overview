<script setup lang="ts">
import { onMounted, ref } from "vue";
import { api, message } from "../api";
import FormError from "../components/FormError.vue";
import { loadApp } from "../store";
import { useTitle } from "../title";
import type { SettingsInfo } from "../types";

useTitle(() => "Settings");
const info = ref<SettingsInfo | null>(null);
const typed = ref("");
const error = ref("");

async function load() {
  info.value = await api.settings();
  typed.value = info.value.folder;
}
/** Runs a step; one that switched the folder is followed by the new folder's data. */
async function attempt(step: () => Promise<unknown>) {
  error.value = "";
  try {
    await step();
  } catch (e) {
    error.value = message(e);
  }
}
const use = (change: () => Promise<void>) => attempt(async () => {
  await change();
  await loadApp();
  await load();
});
const choose = () => attempt(async () => {
  const { folder } = await api.chooseFolder();
  if (!folder) return; // cancelled
  typed.value = folder;
  await use(() => api.useFolder(folder));
});
onMounted(() => attempt(load));
</script>

<template>
  <header class="qhead"><h1>Settings</h1></header>
  <FormError :text="error" />
  <form v-if="info" class="form" @submit.prevent="use(() => api.useFolder(typed))">
    <fieldset><legend>Folder</legend>
      <p class="muted first">Holds <code>projects/</code> with the YAML files and <code>.env</code> with the connections. What is missing is created. Switching moves nothing.</p>
      <template v-if="info.fixed">
        <p><code>{{ info.folder }}</code></p>
        <p class="note">Given with <code>-folder</code> for this run.</p>
      </template>
      <template v-else>
        <label>Path<input v-model="typed" spellcheck="false" autocomplete="off"></label>
        <p class="note">In use: {{ info.folder }}<template v-if="info.folder === info.default"> (default)</template><template v-else><br>Default: {{ info.default }}</template></p>
      </template>
      <div class="b-actions inside">
        <template v-if="!info.fixed">
          <button class="main">Use this path</button>
          <button type="button" @click="choose">Choose…</button>
          <button v-if="info.folder !== info.default" type="button" @click="use(api.useDefaultFolder)">Use default</button>
        </template>
        <button type="button" @click="attempt(api.showFolder)">Show in Finder</button>
      </div>
    </fieldset>
  </form>
</template>
