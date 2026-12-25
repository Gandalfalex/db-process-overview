<script setup lang="ts">
defineProps<{ text?: string; title?: string }>();
</script>

<template><div v-if="text" class="card error" role="alert"><strong>{{ title ?? "Not done" }}</strong><pre>{{ text }}</pre></div></template>
