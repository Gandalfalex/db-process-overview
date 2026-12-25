<script setup lang="ts">
import { ref } from "vue";
import { api, message } from "../api";
import type { Connection } from "../types";
import { markSaved, markUnsaved } from "../unsaved";
import ConnFields from "./ConnFields.vue";

const props = defineProps<{ connection: Connection }>();
const emit = defineEmits<{ saved: [string]; failed: [string] }>();
const conn = ref({ ...props.connection.conn });
const password = ref("");

async function save() {
  try {
    await api.saveConnection(props.connection.key, conn.value, password.value);
    password.value = "";
    markSaved();
    emit("saved", props.connection.key);
  } catch (e) {
    emit("failed", message(e));
  }
}
</script>

<template>
  <form :id="connection.key" class="form" @submit.prevent="save" @input="markUnsaved">
    <fieldset><legend>{{ connection.key }}</legend>
      <p class="muted first">Used by {{ connection.projects.join(", ") }}.<template v-if="!connection.set">&nbsp;<strong>Not set yet.</strong></template></p>
      <p v-if="connection.fixed" class="note">Comes from the environment the app was started in, which wins over the file. Change it there.</p>
      <template v-else>
        <div class="grid"><ConnFields v-model:conn="conn" v-model:password="password" :password-hint="connection.set ? 'unchanged' : ''" /></div>
        <div class="b-actions inside"><button>Save</button></div>
      </template>
    </fieldset>
  </form>
</template>
