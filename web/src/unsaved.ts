import { ref } from "vue";

// Unsaved changes: the editors mark them, leaving the page asks first, and
// every page starts without (router.ts).
// The desktop app asks the page (runbookDirty) before Back, closing a tab
// and quitting, and tells it when the answer was to leave (runbookClean),
// so that nobody is asked twice.

const dirty = ref(false);

export const markUnsaved = () => { dirty.value = true; };
export const markSaved = () => { dirty.value = false; };

/** Whether the page may be left; asks when something would be lost. */
export const mayLeave = () => !dirty.value || confirm("Leave without saving? Your changes are lost.");

declare global {
  interface Window { runbookDirty: () => boolean; runbookClean: () => void }
}
window.runbookDirty = () => dirty.value;
window.runbookClean = markSaved;
addEventListener("beforeunload", (e) => { if (dirty.value) e.preventDefault(); }); // browsers
