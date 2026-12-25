<script setup lang="ts">
import type { EChartsType } from "echarts/core";
import { onMounted, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { chartHeight, chartOption } from "../lib/charts";
import { echarts } from "../lib/echarts";
import { canPick, pickedTimes } from "../lib/marks";
import type { ChartData } from "../lib/result";
import { themeVersion } from "../theme";

const props = defineProps<{ data: ChartData }>();
const emit = defineEmits<{ pick: [from: number, to: number] }>(); // to is exclusive
const router = useRouter();
const el = ref<HTMLElement>();
let chart: EChartsType | undefined;
let width = 0;

function draw() {
  const box = el.value!;
  width = box.clientWidth;
  box.style.height = chartHeight(props.data, width) + "px";
  chart?.dispose();
  chart = echarts.init(box, null, { renderer: "svg" });
  chart.setOption(chartOption(props.data, width));
  chart.on("click", (p: any) => {
    const href = p.data?.row != null && props.data.links?.[p.data.row];
    if (!href) return;
    const e: MouseEvent | undefined = p.event?.event;
    if (e?.metaKey || e?.ctrlKey) open(href);
    else router.push(href);
  });
  if (!props.data.pickable || !canPick(props.data)) return;
  chart.dispatchAction({ type: "takeGlobalCursor", key: "brush", brushOption: { brushType: "lineX", brushMode: "single", z: 10000 } });
  chart.on("brushEnd", (e: any) => {
    const range = e.areas?.[0]?.coordRange;
    if (!range) return; // a click
    chart!.dispatchAction({ type: "brush", areas: [] });
    const times = pickedTimes(props.data, range);
    if (times) emit("pick", ...times);
  });
}

// the calendar's cells and the graph's layout follow the width: draw anew
const resized = new ResizeObserver(() => {
  if (["calendar", "graph"].includes(props.data.type) && Math.abs(el.value!.clientWidth - width) > 8) draw();
  else chart?.resize();
});

onMounted(() => {
  draw();
  resized.observe(el.value!);
});
watch([() => props.data, themeVersion], draw, { flush: "post" });
onUnmounted(() => {
  resized.disconnect();
  chart?.dispose();
});
</script>

<template><div ref="el" :class="['chart', 'chart-' + data.type]" role="img" :aria-label="`${data.type} chart of the result; the rows are in the table below`"></div></template>
