<script setup lang="ts">
import type { Values } from "../lib/urls";
import type { Param } from "../types";

// The parameters above the results. The page holds the values, since a
// draft runs with what is typed here, too.
const props = defineProps<{
  params: Param[];
  errors: Record<string, string>;
  datasources: string[]; // offered as a choice when there are several
  label: string;
}>();
const values = defineModel<Values>("values", { required: true });
const datasource = defineModel<string>("datasource", { required: true });
defineEmits<{ run: [] }>();

const INPUT = { string: "text", int: "number", number: "number", date: "date", datetime: "datetime-local" };
const STEP: Partial<Record<Param["type"], string>> = { int: "1", number: "any" };
const set = (name: string, e: Event) => {
  values.value = { ...values.value, [name]: (e.target as HTMLInputElement | HTMLSelectElement).value };
};
const error = (name: string) => props.errors[name];
</script>

<template>
  <form class="params" @submit.prevent="$emit('run')">
    <label v-for="p in params" :key="p.name" :class="{ invalid: error(p.name) }">
      <span>{{ p.label || p.name }}<template v-if="p.required">&nbsp;<abbr title="required">*</abbr></template></span>
      <select v-if="p.options?.length" :name="p.name" :value="values[p.name]" :required="p.required" @change="set(p.name, $event)">
        <option v-if="!p.required || !values[p.name]" value=""></option>
        <option v-for="o in p.options" :key="o">{{ o }}</option>
      </select>
      <input v-else :name="p.name" :type="INPUT[p.type]" :step="STEP[p.type]" :pattern="p.pattern" :required="p.required"
        :value="values[p.name]" @input="set(p.name, $event)">
      <small v-if="error(p.name)">{{ error(p.name) }}</small>
    </label>
    <label v-if="datasources.length > 1">
      <span>data source</span>
      <select v-model="datasource" name="datasource"><option v-for="d in datasources" :key="d">{{ d }}</option></select>
    </label>
    <button type="submit">{{ label }}</button>
  </form>
</template>
