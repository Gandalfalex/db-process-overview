import { ref } from "vue";
import { createRouter, createWebHistory } from "vue-router";
import { message } from "./api";
import { loadApp } from "./store";
import { markSaved, mayLeave } from "./unsaved";
import BoardView from "./views/BoardView.vue";
import HomeView from "./views/HomeView.vue";
import NotFound from "./views/NotFound.vue";
import QueryView from "./views/QueryView.vue";

declare module "vue-router" {
  interface RouteMeta { needs?: "build" | "settings" | "docs" } // else the page does not exist
}

const build = { needs: "build" } as const;

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/", component: HomeView },
    { path: "/p/:project/:page?", component: BoardView, props: true },
    { path: "/q/:project/:query", component: QueryView, props: true },
    { path: "/new", component: () => import("./views/NewProjectView.vue"), meta: build },
    { path: "/connections", component: () => import("./views/ConnectionsView.vue"), meta: build },
    { path: "/build/:project/:query?", component: () => import("./views/BuilderView.vue"), props: true, meta: build },
    { path: "/layout/:project/:page?", component: () => import("./views/LayoutView.vue"), props: true, meta: build },
    { path: "/overview/:project", component: () => import("./views/LayoutView.vue"), props: (r) => ({ project: r.params.project, overview: true }), meta: build },
    { path: "/sources/:project", component: () => import("./views/SourcesView.vue"), props: true, meta: build },
    { path: "/settings", component: () => import("./views/SettingsView.vue"), meta: { needs: "settings" } },
    { path: "/docs/:page?", component: () => import("./views/DocsView.vue"), props: true, meta: { needs: "docs" } },
    { path: "/:rest(.*)*", component: NotFound },
  ],
  scrollBehavior(to, from, saved) {
    if (saved) return saved;
    const target = to.hash && document.getElementById(decodeURIComponent(to.hash.slice(1)));
    if (target) return { el: target };
    return to.path === from.path ? false : { top: 0 };
  },
});

/** Why the projects could not be loaded, or "". */
export const loadError = ref("");

router.beforeEach(async (to, from) => {
  if (to.path !== from.path && !mayLeave()) return false;
  if (from.matched.length && to.path === from.path && to.hash !== from.hash && JSON.stringify(to.query) === JSON.stringify(from.query)) return;
  try {
    await loadApp();
    loadError.value = "";
  } catch (e) {
    loadError.value = message(e);
  }
});

router.afterEach((to, from, failure) => {
  if (!failure && to.path !== from.path) markSaved();
});
