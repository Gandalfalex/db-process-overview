<script setup lang="ts">
import type { Run } from "../lib/run";
import { chartType } from "../store";

defineProps<{ run: Run; chart: string }>();
</script>

<template>
  <p :class="['pending', 'muted', { 'pending-chart': chartType(chart).drawn }]" role="status">
    <span class="spinner" aria-hidden="true"></span>Running… the result appears here when the query is done.
    <button v-if="run.token.value" type="button" class="link" :disabled="run.cancelling.value" @click="run.cancel">{{ run.cancelling.value ? "Cancelling…" : "Cancel" }}</button>
  </p>
</template>
