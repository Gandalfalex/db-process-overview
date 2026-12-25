<script setup lang="ts">
import { ref } from "vue";
import { api, message } from "../api";
import CopyButton from "./CopyButton.vue";

// Edits a copy of a query's SQL: to run once, or to go on in the builder.
const props = defineProps<{ project: string; query: string; yaml?: string; build: boolean }>();
const emit = defineEmits<{ run: [sql: string]; build: [sql: string] }>();

const sql = ref(""), saved = ref(""), error = ref("");
async function toggle(e: Event) {
  if (!(e.target as HTMLDetailsElement).open || saved.value) return;
  try {
    sql.value = saved.value = (await api.sql(props.project, props.query)).sql;
    error.value = "";
  } catch (err) {
    error.value = message(err);
  }
}
</script>

<template>
  <details class="edit" @toggle="toggle">
    <summary>Edit and run as draft</summary>
    <p v-if="error" class="warn">{{ error }}</p>
    <form class="draft-form" @submit.prevent="emit('run', sql)">
      <textarea v-model="sql" name="sql" rows="10" spellcheck="false" aria-label="SQL to run as a draft" :disabled="!saved"></textarea>
      <div class="draft-actions">
        <button type="submit" :disabled="!saved">Run draft</button>
        <button v-if="build" type="button" class="link" :disabled="!saved" @click="emit('build', sql)">Open in builder to save</button>
        <button type="button" class="link" @click="sql = saved">Reset to saved</button>
        <CopyButton v-if="yaml" :text="() => yaml!">Copy as YAML</CopyButton>
        <span class="muted">Runs once with the parameters above. Same rules as saved queries: one SELECT/WITH, read-only, only this query's params. Not saved; logged.</span>
      </div>
    </form>
  </details>
</template>
