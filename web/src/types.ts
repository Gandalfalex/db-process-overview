// The JSON of the server (internal/server); keep in step with the structs
// there.

export type Cell = string | null; // numbers come as exact decimal text
export type Values = Record<string, string>; // of parameters, by name

export interface Param {
  name: string;
  type: "string" | "int" | "number" | "date" | "datetime";
  label?: string;
  required?: boolean;
  default?: string;
  pattern?: string;
  options?: string[];
}

export interface Link { column: string; query: string; param: string }

export interface Query {
  id: string;
  title: string;
  description?: string;
  datasource?: string; // pinned to it
  chart: string;
  params: Param[];
  link?: Link;
  range?: Range;
}

/** The date params that dragging over the chart sets. */
export interface Range { from: string; to: string }

export interface PanelRef { query: string; width: number }

export interface Page {
  id: string;
  title: string;
  description?: string;
  rows: PanelRef[][];
}

export interface Project {
  name: string;
  title?: string;
  datasources: string[];
  default_datasource: string;
  group?: string[];
  dashboard?: string[];
  queries: Query[];
  pages?: Page[];
}

export interface Folder { name: string; projects: Project[]; folders: Folder[] }

export type ChartKey = "x" | "x_end" | "y" | "color" | "value" | "line";
export interface ChartType { type: string; keys: ChartKey[]; drawn: boolean; wide: boolean; marks: ("x" | "y")[]; range: boolean }

export interface AppInfo {
  desktop: boolean;
  edit: boolean;
  build: boolean;
  settings: boolean;
  docs: boolean;
  charts: ChartType[];
  root: Folder;
}

export interface Column { name: string; type: string }

/** A line at one value of an axis, or a band between two. */
export interface Mark { x?: string[]; y?: string[]; label?: string }

export interface Chart {
  type: string;
  x?: string;
  x_end?: string;
  y?: string[];
  color?: string;
  value?: string;
  line?: string[];
  marks?: Mark[];
}

export interface SqlPart { text: string; bind?: string }

export interface RunResult {
  project: string;
  query: string;
  datasource: string;
  params: Values;
  url: string; // "" when there is no page for it (a draft, a preview)
  columns: Column[];
  rows: Cell[][];
  truncated: boolean;
  duration_ms: number;
  cached: boolean;
  fetched_at: string;
  chart: Chart;
  link?: Link;
  warnings?: string[];
  advice?: string[];
  sql?: SqlPart[];
  draft_yaml?: string;
}

// a run that takes longer: ask for its result with the token
export interface Started { run: string }

export interface BuildParam {
  name: string;
  type: string;
  label: string;
  default: string;
  pattern: string;
  options: string;
  test: string;
  required: boolean;
}

export interface BuildMark { axis: "x" | "y"; from: string; to: string; label: string }

export interface QueryForm {
  id: string;
  title: string;
  description: string;
  datasource: string;
  sql: string;
  chart: string;
  x: string;
  x_end: string;
  y: string;
  color: string;
  value: string;
  line: string;
  marks: BuildMark[];
  range_from: string;
  range_to: string;
  link_column: string;
  link_query: string;
  link_param: string;
  max_rows: string;
  cache: string;
  dashboard: boolean;
  params: BuildParam[];
}

export interface BuilderInfo { rev: string; file: string; comments: boolean; param_types: string[]; form: QueryForm }
export interface FileInfo { file: string; rev: string; project: Project }

export interface DatasourceText { name: string; dsn_env: string; timeout: string; max_rows: string; cache: string }
export interface SourcesInfo { file: string; rev: string; comments: boolean; list: DatasourceText[]; default: string; known: string[] }

export interface Conn { host: string; port: string; service: string; user: string }
export interface Connection { key: string; projects: string[]; set: boolean; fixed: boolean; conn: Conn }

export interface SettingsInfo { folder: string; default: string; fixed: boolean }
export interface Doc { title: string; html: string; pages: { href: string; title: string }[] }
