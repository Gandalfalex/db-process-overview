import type {
  AppInfo, BuilderInfo, Conn, Connection, DatasourceText, Doc, FileInfo, PanelRef, QueryForm, RunResult, SettingsInfo,
  SourcesInfo, SqlPart, Started,
} from "./types";

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public fields: Record<string, string> = {}, // what is wrong, per parameter
    public rev = "", // the project file as it is now, after a conflict
    public refused = false, // the SQL was not allowed to run
  ) {
    super(message);
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let r: Response;
  try {
    r = await fetch("/api" + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "The runbook server does not answer.");
  }
  if (r.status === 204) return undefined as T;
  const text = await r.text();
  let data: any;
  try {
    data = JSON.parse(text);
  } catch {
    throw new ApiError(r.status, text.trim() || `HTTP ${r.status}`);
  }
  if (!r.ok) throw new ApiError(r.status, data.error ?? `HTTP ${r.status}`, data.fields, data.rev, data.refused);
  return data;
}

const e = encodeURIComponent;
const project = (p: string) => "/projects/" + e(p);
const query = (p: string, q: string) => `${project(p)}/queries/${e(q)}`;

export type RunAnswer = RunResult | Started;
type Values = Record<string, string>;

export const api = {
  app: () => call<AppInfo>("GET", "/app"),

  sql: (p: string, q: string) => call<{ sql: string; parts: SqlPart[] }>("GET", `${query(p, q)}/sql`),
  run: (p: string, q: string, params: Values, datasource: string, refresh: boolean) =>
    call<RunAnswer>("POST", `${query(p, q)}/run`, { params, datasource, refresh, async: true }),
  draft: (p: string, q: string, sql: string, params: Values, datasource: string) =>
    call<RunAnswer>("POST", `${query(p, q)}/draft`, { sql, params, datasource }),
  preview: (p: string, isNew: boolean, form: QueryForm) =>
    call<RunAnswer>("POST", `${project(p)}/preview`, { new: isNew, form }),
  result: (run: string) => call<RunAnswer>("GET", `/runs/${run}`),
  cancel: (run: string) => call<void>("POST", `/runs/${run}/cancel`),

  builder: (p: string, q: string) => call<BuilderInfo>("GET", `${q ? query(p, q) : project(p)}/builder`),
  binds: (sql: string) => call<string[]>("POST", "/binds", { sql }),
  saveQuery: (p: string, q: string, rev: string, form: QueryForm) =>
    q ? call<{ id: string }>("PUT", query(p, q), { rev, form }) : call<{ id: string }>("POST", `${project(p)}/queries`, { rev, form }),

  file: (p: string) => call<FileInfo>("GET", `${project(p)}/file`),
  savePage: (p: string, page: string, body: { rev: string; id: string; title: string; description: string; rows: PanelRef[][] }) =>
    page ? call<{ id: string }>("PUT", `${project(p)}/pages/${e(page)}`, body) : call<{ id: string }>("POST", `${project(p)}/pages`, body),
  deletePage: (p: string, page: string, rev: string) => call<void>("DELETE", `${project(p)}/pages/${e(page)}?rev=${e(rev)}`),
  saveDashboard: (p: string, rev: string, queries: string[]) => call<void>("PUT", `${project(p)}/dashboard`, { rev, queries }),

  sources: (p: string) => call<SourcesInfo>("GET", `${project(p)}/datasources`),
  saveSources: (p: string, body: { rev: string; list: DatasourceText[]; default: string; new_name: string; new_env: string }) =>
    call<{ missing_connection?: string }>("PUT", `${project(p)}/datasources`, body),

  createProject: (body: { title: string; name: string; datasource: string; env: string; conn: Conn; password: string }) =>
    call<{ project: string; query: string; warning?: string }>("POST", "/projects", body),
  connections: () => call<Connection[]>("GET", "/connections"),
  saveConnection: (key: string, conn: Conn, password: string) => call<void>("PUT", `/connections/${e(key)}`, { conn, password }),

  settings: () => call<SettingsInfo>("GET", "/settings"),
  useFolder: (folder: string) => call<void>("PUT", "/settings", { folder }),
  useDefaultFolder: () => call<void>("PUT", "/settings", { default: true }),
  chooseFolder: () => call<{ folder: string }>("POST", "/settings/choose"),
  showFolder: () => call<void>("POST", "/settings/show"),

  doc: (page: string) => call<Doc>("GET", page ? `/docs/${e(page)}` : "/docs"),
};

export const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
