<script setup lang="ts">
defineProps<{ text: string }>();
</script>

<template><div v-if="text" class="card error form-error" role="alert"><strong>Not done</strong><pre>{{ text }}</pre></div></template>
