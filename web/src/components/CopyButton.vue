<script setup lang="ts">
import { ref } from "vue";

const props = defineProps<{ text: () => string }>();
const label = ref("");

async function copy() {
  try {
    await navigator.clipboard.writeText(props.text());
    label.value = "Copied";
  } catch {
    label.value = "Could not copy";
  }
  setTimeout(() => (label.value = ""), 1200);
}
</script>

<template><button type="button" class="link" @click="copy"><template v-if="label">{{ label }}</template><slot v-else /></button></template>
