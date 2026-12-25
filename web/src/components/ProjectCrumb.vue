<script setup lang="ts">
import { boardPath } from "../lib/urls";
import type { Project } from "../types";

// Where a page belongs: the folders of its project, and the project.
defineProps<{ project: Project; foldersOnly?: boolean }>();
</script>

<template>
  <p class="crumb"><template v-if="project.group?.length">{{ project.group.join(" / ") }} / </template><RouterLink v-if="!foldersOnly" :to="boardPath(project.name)">{{ project.title || project.name }}</RouterLink></p>
</template>
