import { computed, shallowRef } from "vue";
import { api } from "./api";
import type { AppInfo, ChartType, Folder, Project } from "./types";

// What every page needs: what is turned on, and the projects. It is loaded
// again on each navigation, so changed project files show up.

const info = shallowRef<AppInfo | null>(null);
let last = "";

/** Loads /api/app; an unchanged answer changes nothing. */
export async function loadApp() {
  const fresh = await api.app();
  const text = JSON.stringify(fresh);
  if (text === last) return;
  last = text;
  info.value = fresh;
}

export const loaded = computed(() => info.value !== null);

/** The app's data; only used once it is loaded. */
export const app = computed<AppInfo>(() => info.value!);

export function projectsOf(f: Folder): Project[] {
  return [...f.projects, ...f.folders.flatMap(projectsOf)];
}

/** Every project, in the order of the sidebar. */
export const projects = computed(() => (info.value ? projectsOf(info.value.root) : []));

export const findProject = (name: string) => projects.value.find((p) => p.name === name);

export const chartType = (type: string): ChartType =>
  app.value.charts.find((c) => c.type === type) ?? { type, keys: [], drawn: false, wide: false, marks: [], range: false };

/** Why an address leads nowhere, or "". */
export function lost(project: string, query?: string, page?: string) {
  const p = findProject(project);
  if (!p) return `unknown project ${project}`;
  if (query && !p.queries.some((q) => q.id === query)) return `project ${project} has no query ${query}`;
  if (page && !p.pages?.some((x) => x.id === page)) return `project ${project} has no page ${page}`;
  return "";
}
