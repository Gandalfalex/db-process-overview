<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { cellLink, isNumeric, visibleRows, type Sort } from "../lib/result";
import type { LinkFn } from "../lib/urls";
import type { RunResult } from "../types";

const props = defineProps<{ result: RunResult; link: LinkFn; filter?: string }>();

// more rows than anyone reads make the page slow; sorting and filtering
// still go over all of them
const CHUNK = 1000;
const limit = ref(CHUNK);
const sort = ref<Sort | null>(null);
watch(() => props.result, (now, old) => {
  limit.value = CHUNK;
  if (now.columns.map((c) => c.name).join() !== old.columns.map((c) => c.name).join()) sort.value = null;
});

const numeric = computed(() => props.result.columns.map((c) => isNumeric(c.type)));
const rows = computed(() => visibleRows(props.result, props.filter ?? "", sort.value));

function sortBy(column: number) {
  sort.value = { column, descending: sort.value?.column === column && !sort.value.descending };
}
const sorted = (i: number) => (sort.value?.column !== i ? undefined : sort.value.descending ? "descending" : "ascending");
</script>

<template>
  <div class="scroll">
    <table>
      <thead><tr>
        <th v-for="(c, i) in result.columns" :key="i" :title="c.type" tabindex="0" :class="{ num: numeric[i] }" :aria-sort="sorted(i)"
          @click="sortBy(i)" @keydown.enter.prevent="sortBy(i)" @keydown.space.prevent="sortBy(i)">{{ c.name }}</th>
      </tr></thead>
      <tbody>
        <tr v-for="r in rows.slice(0, limit)" :key="r">
          <td v-for="(v, i) in result.rows[r]" :key="i" :class="{ num: numeric[i] }"><span v-if="v === null" class="null">NULL</span><RouterLink v-else-if="cellLink(result, link, i, v)" :to="cellLink(result, link, i, v)">{{ v }}</RouterLink><template v-else>{{ v }}</template></td>
        </tr>
      </tbody>
    </table>
    <p v-if="rows.length > limit"><button type="button" class="link" @click="limit += CHUNK">Show more: {{ limit }} of {{ rows.length }} rows</button></p>
  </div>
</template>
