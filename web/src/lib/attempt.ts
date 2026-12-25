import { ref, type Ref } from "vue";
import { ApiError, message } from "../api";

/**
 * Steps that can fail, one at a time: the error to show, and busy while one
 * runs. file is the project file the page has read; when someone else changed
 * it, the refusal names its new revision, and trying again overwrites.
 */
export function useAttempt(file?: Ref<{ rev: string } | null>) {
  const error = ref(""), busy = ref(false);
  async function attempt(step: () => Promise<unknown>) {
    if (busy.value) return;
    busy.value = true;
    error.value = "";
    try {
      await step();
    } catch (e) {
      error.value = message(e);
      if (file?.value && e instanceof ApiError && e.rev) file.value.rev = e.rev;
      scrollTo({ top: 0 });
    } finally {
      busy.value = false;
    }
  }
  return { error, busy, attempt };
}
