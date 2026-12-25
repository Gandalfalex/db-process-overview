<script setup lang="ts">
import { useRoute } from "vue-router";
import { useTitle } from "../title";

defineProps<{ what?: string }>();
const route = useRoute();
useTitle(() => "Not found");
</script>

<template>
  <h1>Not found</h1>
  <p class="muted">{{ what || `no page at ${route.path}` }}</p>
</template>
