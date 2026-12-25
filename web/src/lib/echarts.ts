// Only the parts of ECharts that lib/charts.ts uses.
import {
  BarChart, BoxplotChart, CandlestickChart, CustomChart, GaugeChart, GraphChart, HeatmapChart, LineChart, PieChart, SankeyChart, ScatterChart, TreemapChart,
} from "echarts/charts";
import {
  BrushComponent, CalendarComponent, DataZoomComponent, GraphicComponent, GridComponent, LegendComponent, TitleComponent, ToolboxComponent, TooltipComponent, VisualMapComponent,
} from "echarts/components";
import * as echarts from "echarts/core";
import { LabelLayout } from "echarts/features";
import { SVGRenderer } from "echarts/renderers";

echarts.use([
  BarChart, BoxplotChart, CandlestickChart, CustomChart, GaugeChart, GraphChart, HeatmapChart, LineChart, PieChart, SankeyChart, ScatterChart, TreemapChart,
  BrushComponent, ToolboxComponent, // picking a time range
  CalendarComponent, DataZoomComponent, GraphicComponent, GridComponent, LegendComponent, TitleComponent, TooltipComponent, VisualMapComponent,
  LabelLayout, SVGRenderer,
]);

export { echarts };
