<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";
import FormError from "./components/FormError.vue";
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
      <FormError :text="loadError" title="Could not update" />
      <RouterView v-if="exists" :key="route.path" />
      <NotFound v-else />
    </main>
  </template>
  <main v-else-if="loadError" class="alone"><FormError :text="loadError" title="Could not load" /></main>
</template>
