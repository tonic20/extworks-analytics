<script setup lang="ts">
import { computed, ref } from 'vue'
import { live } from './live'
import type { Project } from './projects'
const props = defineProps<{ project: Project }>()
const failed = ref('')
const icon = computed(() => {
  const p = props.project
  if (!live || (!p.website && !p.origins?.some((o) => o.startsWith('https://')))) return ''
  return '/admin/api/projects/' + encodeURIComponent(p.id) + '/icon?v=' + p.revision
})
</script>
<template>
  <img
    v-if="icon && failed !== icon"
    class="project-icon"
    :key="icon"
    alt=""
    :src="icon"
    referrerpolicy="no-referrer"
    @error="failed = icon"
  />
  <span v-else class="project-icon letter" aria-hidden="true">{{
    project.name.trim().charAt(0).toUpperCase()
  }}</span>
</template>
<style scoped>
.project-icon {
  width: 22px;
  height: 22px;
  flex-shrink: 0;
  object-fit: contain;
  border-radius: 5px;
}
.letter {
  display: inline-grid;
  place-items: center;
  background: var(--tint);
  color: var(--brand);
  font-weight: 700;
  font-size: 13px;
}
</style>
