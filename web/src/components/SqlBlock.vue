<script setup lang="ts">
import { ref, watch } from "vue";
import { api, message } from "../api";
import { lookup } from "../lib/params";
import type { Values } from "../lib/urls";
import type { SqlPart } from "../types";

// A query's statement, folded; after a run each bind variable carries the
// value it ran with. A draft brings its own parts.
const props = defineProps<{ project: string; query: string; ranWith?: Values; parts?: SqlPart[]; startOpen?: boolean }>();
const open = ref(props.startOpen ?? false);
const loaded = ref<SqlPart[]>([]);
const error = ref("");

watch([open, () => props.parts, () => props.query], async () => {
  if (!open.value || props.parts) return;
  try {
    loaded.value = (await api.sql(props.project, props.query)).parts;
    error.value = "";
  } catch (e) {
    error.value = message(e);
  }
}, { immediate: true });
</script>

<template>
  <details class="sql" :open="open" @toggle.self="open = ($event.target as HTMLDetailsElement).open">
    <summary>SQL</summary>
    <p v-if="error" class="warn">{{ error }}</p>
    <pre v-else class="sqltext"><template v-for="(p, i) in parts ?? loaded" :key="i"><mark v-if="p.bind" title="bind variable">{{ p.text }}<span v-if="ranWith" class="bv">{{ lookup(ranWith, p.bind) || "NULL" }}</span></mark><template v-else>{{ p.text }}</template></template></pre>
    <slot />
  </details>
</template>
