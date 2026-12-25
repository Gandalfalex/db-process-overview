import { ref } from "vue";

// Auto follows the OS; Light and Dark are remembered per browser.
export type Theme = "auto" | "light" | "dark";

const read = (v: string | null): Theme => (v === "light" || v === "dark" ? v : "auto");

export const theme = ref<Theme>("auto");
/** Counts up whenever the colours change; charts draw anew on it. */
export const themeVersion = ref(0);

const osDark = matchMedia("(prefers-color-scheme: dark)");

export const isDark = () => (theme.value === "auto" ? osDark.matches : theme.value === "dark");

function apply(t: Theme) {
  theme.value = t;
  if (t === "auto") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = t;
  themeVersion.value++;
}

export function setTheme(t: Theme) {
  if (t === "auto") localStorage.removeItem("theme");
  else localStorage.setItem("theme", t);
  apply(t);
}

apply(read(localStorage.getItem("theme")));
osDark.addEventListener("change", () => themeVersion.value++);
// changed in another tab
addEventListener("storage", (e) => { if (e.key === "theme") apply(read(e.newValue)); });
