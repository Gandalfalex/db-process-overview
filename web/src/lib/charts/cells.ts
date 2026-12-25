// The charts that shade cells by a value.
import { isDark } from "../../theme";
import { compareValues, key } from "../palette";
import type { ChartData } from "../result";
import { dayKey, toTime } from "../time";
import { cartesian, col, css, esc, itemTip, labels, lines, ramp, strong, sumBy } from "./base";
import { clamp, extent, fmtNum, toNum } from "./numbers";

/** The scale from the smallest to the largest value, 0 to 1 included, with its key below the chart. */
function shade(values: number[]) {
  const [min, max] = extent(values, 0, 1);
  return {
    type: "continuous", min, max, calculable: false, orient: "horizontal", left: 0, bottom: 0, itemHeight: 160, itemWidth: 10,
    text: [String(max), String(min)], textGap: 8, textStyle: { color: css("muted"), fontSize: 11 }, inRange: { color: ramp() },
  };
}

const cell = () => ({
  type: "heatmap", itemStyle: { borderColor: css("panel"), borderWidth: 2, borderRadius: 3 },
  emphasis: { itemStyle: { borderColor: css("text"), borderWidth: 1 } },
});

// --- heatmap: x and y as sorted categories

export function heatmap(d: ChartData) {
  const vi = col(d, d.value);
  const sorted = (name: string | undefined) => {
    const i = col(d, name), values = [...new Set(d.rows.map((r) => key(r[i])))].sort(compareValues);
    const at = new Map(values.map((v, k) => [v, k]));
    return { names: labels(values), at: d.rows.map((r) => at.get(key(r[i]))!) };
  };
  const x = sorted(d.x), y = sorted(d.y[0]), values = d.rows.map((r) => toNum(r[vi]));
  const scale = shade(values.filter((v) => v != null));
  // cell text: light on the strong end of the ramp, dark on the weak end
  // (the ramp runs dark-to-light in dark mode, so the ends swap)
  const isStrong = (v: number | null) => v != null && (v - scale.min) / (scale.max - scale.min) > 0.55;
  const ink = (v: number | null) => (isStrong(v) !== isDark() ? "#ffffff" : "#1d1d1b");
  return {
    ...cartesian({
      grid: { top: 8, bottom: 44 },
      tooltip: itemTip((p) => lines(`${esc(d.y[0])} ${esc(y.names[p.value[1]])} · ${esc(d.x)} ${esc(x.names[p.value[0]])}`, `${esc(d.value)}: ${strong(p.value[2] ?? "–")}`)),
      x: { type: "category", data: x.names, axisLine: { show: false } },
      y: { type: "category", data: y.names, inverse: true, splitLine: { show: false }, axisLine: { show: false } },
      series: [{
        ...cell(), data: values.map((v, i) => ({ value: [x.at[i], y.at[i], v], label: { color: ink(v) } })),
        label: { show: x.names.length * y.names.length <= 240 && x.names.length <= 30, fontSize: 10, formatter: (p: any) => p.value[2] || "" },
      }],
    }),
    visualMap: scale,
  };
}

// --- calendar: a cell per day; weeks run left to right, Monday on top. At
// most the last year of the data is shown

const DAY = 86400000;

function calendarSpan(d: ChartData) {
  const xi = col(d, d.x), times = d.rows.flatMap((r) => toTime(r[xi]) ?? []);
  const [from, last] = extent(times.length ? times : [Date.now()]);
  // at least twelve weeks, so a few days still read as a calendar
  const first = clamp(from, last - 365 * DAY, last - 83 * DAY);
  const monday = (t: number) => t - ((new Date(t).getDay() + 6) % 7) * DAY;
  return { first, last, weeks: Math.round((monday(last) - monday(first)) / (7 * DAY)) + 1 };
}

/** The side of a day's cell: the calendar fills the width. */
export const calendarCell = (d: ChartData, width: number) => clamp(Math.floor((width - 56) / calendarSpan(d).weeks), 10, 26);

export function calendar(d: ChartData, width: number) {
  const xi = col(d, d.x), { first, last } = calendarSpan(d), size = calendarCell(d, width);
  const shown = [...d.rows.keys()].filter((i) => (toTime(d.rows[i][xi]) ?? 0) >= first - DAY);
  const days = [...sumBy(d, d.value, (r) => dayKey(toTime(r[xi])!), shown)].map(([day, { value }]) => [day, value] as const);
  return {
    tooltip: itemTip((p) => lines(new Date(toTime(p.value[0])!).toDateString(), `${esc(d.value)}: ${strong(fmtNum(p.value[1]))}`)),
    visualMap: shade(days.map(([, v]) => v)),
    calendar: {
      range: [dayKey(first), dayKey(last)], left: 36, top: 24, cellSize: [size, size], orient: "horizontal",
      // days without a row: a faint cell
      itemStyle: { color: css("line"), opacity: 0.5, borderColor: css("panel"), borderWidth: 2, borderRadius: 3 },
      splitLine: { show: false },
      dayLabel: { firstDay: 1, nameMap: ["S", "M", "T", "W", "T", "F", "S"], color: css("muted"), fontSize: 10 },
      monthLabel: { color: css("muted"), fontSize: 11 },
      yearLabel: { show: false },
    },
    series: [{ ...cell(), coordinateSystem: "calendar", data: days }],
  };
}
