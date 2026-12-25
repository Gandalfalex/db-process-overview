import { watchEffect } from "vue";

/** Sets the title of the window while the page is shown. */
export const useTitle = (title: () => string) => watchEffect(() => { document.title = title(); });
