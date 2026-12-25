<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";
import SideBar from "./components/SideBar.vue";
import { loadError } from "./router";
import { app, loaded } from "./store";
import NotFound from "./views/NotFound.vue";

const route = useRoute();
const exists = computed(() => !route.meta.needs || app.value[route.meta.needs]);
</script>

<template>
  <template v-if="loaded">
    <SideBar />
    <main>
      <div v-if="loadError" class="card error form-error" role="alert"><strong>Could not update</strong><pre>{{ loadError }}</pre></div>
      <RouterView v-if="exists" :key="route.path" />
      <NotFound v-else />
    </main>
  </template>
  <main v-else-if="loadError">
    <h1>Could not load</h1>
    <p class="muted">{{ loadError }}</p>
  </main>
</template>
