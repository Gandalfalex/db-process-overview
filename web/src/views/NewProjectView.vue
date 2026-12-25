<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { api, message } from "../api";
import ConnFields from "../components/ConnFields.vue";
import FormError from "../components/FormError.vue";
import { queryPath } from "../lib/urls";
import { useTitle } from "../title";
import { markSaved, markUnsaved, useUnsaved } from "../unsaved";

useTitle(() => "New project");
useUnsaved();
const router = useRouter();
const form = reactive({ title: "", name: "", datasource: "prod", env: "", conn: { host: "", port: "1521", service: "", user: "" }, password: "" });
const known = ref<string[]>([]); // variables other projects use
const error = ref("");
const busy = ref(false);
const title = ref<HTMLInputElement>();

onMounted(async () => {
  title.value?.focus();
  try {
    known.value = (await api.connections()).map((c) => c.key);
  } catch (e) {
    error.value = message(e);
  }
});

async function create() {
  busy.value = true;
  error.value = "";
  try {
    const made = await api.createProject(form);
    markSaved();
    if (made.warning) router.push({ path: "/connections", state: { warning: made.warning } });
    else router.push(queryPath(made.project, made.query));
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <header class="qhead"><h1>New project</h1><p class="muted">Becomes one YAML file. More data sources can be added there later.</p></header>
  <FormError :text="error" />
  <form class="form" @submit.prevent="create" @input="markUnsaved" @change="markUnsaved">
    <fieldset><legend>Project</legend>
      <div class="grid">
        <label class="two">Title<input ref="title" v-model="form.title" required></label>
        <label>Name (file and address)<input v-model="form.name" pattern="[a-z0-9][a-z0-9_\-]*" placeholder="made from the title"></label>
      </div>
    </fieldset>
    <fieldset><legend>Database (Oracle)</legend>
      <div class="grid">
        <label>Data source name<input v-model="form.datasource" pattern="[a-z0-9][a-z0-9_\-]*" required></label>
        <label v-if="known.length" class="two">Connection<select v-model="form.env"><option value="">new, as entered below</option><option v-for="k in known" :key="k" :value="k">same as {{ k }}</option></select></label>
      </div>
      <template v-if="!form.env">
        <div class="grid spaced"><ConnFields v-model:conn="form.conn" v-model:password="form.password" /></div>
        <p class="note">Stored in the .env file as plain text, readable by your user only. Leave host, service, user and password empty to add them later under Connections.</p>
      </template>
    </fieldset>
    <div class="b-actions"><button class="main" :class="{ busy }" :disabled="busy">Create and test connection</button><RouterLink to="/">Cancel</RouterLink></div>
  </form>
</template>
