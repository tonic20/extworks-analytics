<script setup lang="ts">
import { shallowRef, ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import App from './App.vue'
import Projects from './Projects.vue'
import Agents from './Agents.vue'
import { live } from './live'
import { api, agentsEnabled, type Project } from './projects'
import { samples } from './demo'
const route = useRoute()
const projects = shallowRef<Project[]>(live ? [] : samples())
const loading = ref(live),
  error = ref(false)
async function reload() {
  try {
    projects.value = await api()
    error.value = false
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  if (live) void reload()
})
</script>
<template>
  <div v-if="loading || error" class="shell empty">
    {{ error ? 'Could not load projects.' : 'Loading projects…' }}
    <button v-if="error" class="link" @click="reload">Retry</button>
  </div>
  <Agents
    v-else-if="live && agentsEnabled && route.params.page === 'agents'"
    :projects="projects"
    @refresh="reload"
  />
  <Projects
    v-else-if="live && (!projects.length || route.params.page === 'projects')"
    :projects="projects"
    @refresh="reload"
  />
  <App v-else :catalog="projects" />
</template>
