<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from "vue";
import { useRouter } from "vue-router";
import { canPick } from "../lib/marks";
import { age, cellLink, chartData, markdown, viewKind } from "../lib/result";
import { fmtTime } from "../lib/time";
import type { LinkFn, RangeNav } from "../lib/urls";
import { app, chartType } from "../store";
import type { RunResult } from "../types";
import CopyButton from "./CopyButton.vue";
import DataTable from "./DataTable.vue";

// A result: its numbers, warnings, and the rows as chart, card or table.
const props = defineProps<{ title: string; result: RunResult; link: LinkFn; range?: RangeNav; copy?: boolean }>();
defineEmits<{ refresh: [] }>();

const ChartBox = defineAsyncComponent(() => import("./ChartBox.vue")); // with ECharts, which is large

const kind = computed(() => viewKind(props.result));
const drawn = computed(() => {
  if (!chartType(kind.value).drawn) return null;
  const data = chartData(props.result, props.link);
  return { ...data, picked: props.range?.picked, pickable: !!props.range && canPick(data) };
});
const router = useRouter();
const pick = (from: number, to: number) => router.push(props.range!.pick(from, to));
const stat = computed(() => props.result.rows[0]?.[props.result.columns.findIndex((c) => c.name === props.result.chart.y?.[0])]);
const address = () => new URL(props.result.url, location.href).href;
const filter = ref("");
const showRows = ref(false);
</script>

<template>
  <div class="meta">
    <span><strong>{{ result.rows.length }}</strong> rows{{ result.truncated ? " (cut off)" : "" }}</span>
    <span>{{ result.duration_ms }} ms</span>
    <span>{{ result.datasource }}</span>
    <template v-if="result.cached">
      <span :title="`Fetched ${fmtTime(Date.parse(result.fetched_at))}; reused instead of asking the database again`">cached · {{ age(result.fetched_at) }}</span>
      <button type="button" class="link" @click="$emit('refresh')">Refresh</button>
    </template>
    <span v-if="drawn?.pickable" title="Sets the time range for every query here that takes one">drag over the chart to pick a time range</span>
    <RouterLink v-if="range?.clear" :to="range.clear">Clear range</RouterLink>
    <template v-if="copy && result.url">
      <CopyButton v-if="app.desktop" :text="() => markdown(title, result)">Copy result</CopyButton>
      <CopyButton v-else :text="address">Copy link</CopyButton>
    </template>
    <input v-if="kind === 'table' && (filter || result.rows.length > 5)" v-model="filter" type="search" class="filter" placeholder="Filter rows" aria-label="Filter rows">
  </div>
  <p v-for="w in result.warnings" :key="w" class="warn">{{ w }}</p>
  <p v-for="a in result.advice" :key="a" class="hint"><strong>Chart check:</strong> {{ a }}</p>

  <template v-if="drawn">
    <ChartBox :data="drawn" @pick="pick" />
    <details class="rows" @toggle="showRows = ($event.target as HTMLDetailsElement).open">
      <summary>Table</summary>
      <DataTable v-if="showRows" :result="result" :link="link" />
    </details>
  </template>
  <div v-else-if="kind === 'stat'" class="stat"><span class="value">{{ stat ?? "–" }}</span><span class="muted">{{ result.chart.y?.[0] }}</span></div>
  <dl v-else-if="kind === 'kv'" class="kv">
    <template v-for="(c, i) in result.columns" :key="i">
      <dt>{{ c.name }}</dt>
      <dd><span v-if="result.rows[0][i] === null" class="null">NULL</span><RouterLink v-else-if="cellLink(result, link, i, result.rows[0][i])" :to="cellLink(result, link, i, result.rows[0][i])">{{ result.rows[0][i] }}</RouterLink><template v-else>{{ result.rows[0][i] }}</template></dd>
    </template>
  </dl>
  <DataTable v-else-if="result.rows.length" :result="result" :link="link" :filter="filter" />
  <p v-else class="muted empty">No rows.</p>
</template>
