<script setup lang="ts">
import type { Conn } from "../types";

// An Oracle connection. The password is never sent to the page.
const conn = defineModel<Conn>("conn", { required: true });
const password = defineModel<string>("password", { required: true });
defineProps<{ passwordHint?: string }>();
const set = (key: keyof Conn, e: Event) => { conn.value = { ...conn.value, [key]: (e.target as HTMLInputElement).value }; };
</script>

<template>
  <label class="two">Host<input :value="conn.host" spellcheck="false" autocomplete="off" @input="set('host', $event)"></label>
  <label>Port<input :value="conn.port" placeholder="1521" inputmode="numeric" @input="set('port', $event)"></label>
  <label>Service name<input :value="conn.service" spellcheck="false" autocomplete="off" @input="set('service', $event)"></label>
  <label>User (read-only)<input :value="conn.user" spellcheck="false" autocomplete="off" @input="set('user', $event)"></label>
  <label>Password<input v-model="password" type="password" autocomplete="off" :placeholder="passwordHint"></label>
</template>
