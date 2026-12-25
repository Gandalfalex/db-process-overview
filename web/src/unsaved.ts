import { onUnmounted, ref } from "vue";

// Unsaved changes: the editors mark them, and leaving the page asks first.
// The desktop app asks the page (runbookDirty) before Back, closing a tab
// and quitting, and tells it when the answer was to leave (runbookClean),
// so that nobody is asked twice.

const dirty = ref(false);

export const markUnsaved = () => { dirty.value = true; };
export const markSaved = () => { dirty.value = false; };

/** Whether the page may be left; asks when something would be lost. */
export function mayLeave() {
  if (dirty.value && !confirm("Leave without saving? Your changes are lost.")) return false;
  dirty.value = false;
  return true;
}

/** For a page with a form: it starts without changes and takes them along. */
export function useUnsaved() {
  markSaved();
  onUnmounted(markSaved);
}

declare global {
  interface Window { runbookDirty: () => boolean; runbookClean: () => void }
}
window.runbookDirty = () => dirty.value;
window.runbookClean = markSaved;
addEventListener("beforeunload", (e) => { if (dirty.value) e.preventDefault(); }); // browsers
