<script setup lang="ts">
import { nextTick, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, ApiError, message } from "../api";
import FormError from "../components/FormError.vue";
import { useTitle } from "../title";
import type { Doc } from "../types";
import NotFound from "./NotFound.vue";

const props = defineProps<{ page?: string }>();
const route = useRoute(), router = useRouter();
const doc = ref<Doc | null>(null);
const error = ref(""), unknown = ref(false);
useTitle(() => doc.value?.title ?? "Docs");

onMounted(async () => {
  try {
    doc.value = await api.doc(props.page ?? "");
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) unknown.value = true;
    else error.value = message(e);
    return;
  }
  await nextTick();
  if (route.hash) document.getElementById(decodeURIComponent(route.hash.slice(1)))?.scrollIntoView();
});

// links inside the text go through the router, like all others
function follow(e: MouseEvent) {
  const href = (e.target as Element).closest("a")?.getAttribute("href");
  if (!href || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  if (!href.startsWith("/") && !href.startsWith("#")) return;
  e.preventDefault();
  router.push(href.startsWith("#") ? route.path + href : href);
}
</script>

<template>
  <NotFound v-if="unknown" what="no such docs page" />
  <FormError v-else-if="error" :text="error" title="Could not load" />
  <div v-else-if="doc" class="doc-wrap">
    <nav class="doc-nav" aria-label="Docs"><RouterLink v-for="p in doc.pages" :key="p.href" :to="p.href">{{ p.title }}</RouterLink></nav>
    <!-- made by the server from docs/*.md, with raw HTML left out -->
    <article class="doc" @click="follow" v-html="doc.html"></article>
  </div>
</template>
