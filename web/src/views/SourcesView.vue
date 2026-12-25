<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { api } from "../api";
import FormError from "../components/FormError.vue";
import ProjectCrumb from "../components/ProjectCrumb.vue";
import { useAttempt } from "../lib/attempt";
import { boardPath } from "../lib/urls";
import { findProject, lost } from "../store";
import { useTitle } from "../title";
import type { SourcesInfo } from "../types";
import { markSaved, markUnsaved } from "../unsaved";
import NotFound from "./NotFound.vue";

const props = defineProps<{ project: string }>();
useTitle(() => "Data sources · " + props.project);
const router = useRouter();
const p = computed(() => findProject(props.project));
const info = ref<SourcesInfo | null>(null);
const removed = reactive(new Set<string>());
const added = reactive({ name: "", env: "" });
const { error, busy, attempt } = useAttempt(info);

onMounted(() => {
  if (p.value) attempt(async () => { info.value = await api.sources(props.project); });
});

const save = () => attempt(async () => {
  const s = info.value!;
  const out = await api.saveSources(props.project, {
    rev: s.rev, list: s.list.filter((d) => !removed.has(d.name)), default: s.default, new_name: added.name, new_env: added.env,
  });
  markSaved();
  router.push(out.missing_connection ? "/connections#" + out.missing_connection : boardPath(props.project));
});
</script>

<template>
  <NotFound v-if="!p" :what="lost(project)" />
  <template v-else>
    <header class="qhead">
      <ProjectCrumb :project="p" />
      <h1>Data sources</h1>
      <p class="muted">The databases this project's queries run on; the form above the results lets you switch. The connection strings themselves are under <RouterLink to="/connections">Connections</RouterLink>.</p>
    </header>
    <FormError :text="error" />
    <form v-if="info" class="form" @submit.prevent="save" @input="markUnsaved">
      <p v-if="info.comments" class="warn">The data sources have comments in the YAML file. Saving here drops those; comments in the rest of the file stay.</p>
      <fieldset><legend>In use</legend>
        <table class="ds-table">
          <thead><tr><th>Name</th><th>Connection variable</th><th>Timeout</th><th>Row limit</th><th>Keep results</th><th>Default</th><th>Remove</th></tr></thead>
          <tbody>
            <tr v-for="d in info.list" :key="d.name">
              <td><strong>{{ d.name }}</strong></td>
              <td><input v-model="d.dsn_env" list="env-keys" pattern="[A-Za-z_][A-Za-z0-9_]*" required spellcheck="false" :aria-label="`connection variable of ${d.name}`"></td>
              <td><input v-model="d.timeout" placeholder="30s" :aria-label="`timeout of ${d.name}`"></td>
              <td><input v-model="d.max_rows" placeholder="500" inputmode="numeric" :aria-label="`row limit of ${d.name}`"></td>
              <td><input v-model="d.cache" placeholder="2m" :aria-label="`keep results of ${d.name}`"></td>
              <td><input v-model="info.default" type="radio" name="default" :value="d.name" :aria-label="`${d.name} is the default`"></td>
              <td><input type="checkbox" :checked="removed.has(d.name)" :aria-label="`remove ${d.name}`" @change="removed.has(d.name) ? removed.delete(d.name) : removed.add(d.name)"></td>
            </tr>
          </tbody>
        </table>
        <datalist id="env-keys"><option v-for="k in info.known" :key="k">{{ k }}</option></datalist>
        <p class="note">Queries pinned to a data source keep it; one that is still in use cannot be removed. Renaming: add the new one, then remove the old one.</p>
      </fieldset>
      <fieldset><legend>Add one</legend>
        <div class="grid">
          <label>Name<input v-model="added.name" pattern="[a-z0-9][a-z0-9_\-]*" placeholder="test"></label>
          <label class="two">Connection<select v-model="added.env"><option value="">its own: enter it under Connections next</option><option v-for="k in info.known" :key="k" :value="k">same as {{ k }}</option></select></label>
        </div>
      </fieldset>
      <div class="b-actions"><button class="main" :class="{ busy }" :disabled="busy">Save</button><RouterLink :to="boardPath(project)">Cancel</RouterLink><span class="muted">Saves to {{ info.file }}</span></div>
    </form>
  </template>
</template>
