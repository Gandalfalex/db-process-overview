<script setup lang="ts">
import { nextTick, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { api, ApiError, message } from "../api";
import { useTitle } from "../title";
import type { Doc } from "../types";
import NotFound from "./NotFound.vue";

const props = defineProps<{ page?: string }>();
const route = useRoute(), router = useRouter();
const doc = ref<Doc | null>(null);
const error = ref("");
useTitle(() => doc.value?.title ?? "Docs");

onMounted(async () => {
  try {
    doc.value = await api.doc(props.page ?? "");
  } catch (e) {
    error.value = e instanceof ApiError && e.status === 404 ? "no such docs page" : message(e);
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
const isCurrent = (href: string) => href === (props.page ? "/docs/" + props.page : "/docs");
</script>

<template>
  <NotFound v-if="error" :what="error" />
  <div v-else-if="doc" class="doc-wrap">
    <nav class="doc-nav" aria-label="Docs"><RouterLink v-for="p in doc.pages" :key="p.href" :to="p.href" :aria-current="isCurrent(p.href) ? 'page' : undefined">{{ p.title }}</RouterLink></nav>
    <!-- made by the server from docs/*.md, with raw HTML left out -->
    <article class="doc" @click="follow" v-html="doc.html"></article>
  </div>
</template>
