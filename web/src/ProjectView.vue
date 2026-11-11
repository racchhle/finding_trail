<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, type Project } from './api'
import ProjectSummary from './ProjectSummary.vue'
import ReportsPanel from './ReportsPanel.vue'
import ScopePanel from './ScopePanel.vue'
import FindingBoard from './FindingBoard.vue'
import ImportsPanel from './ImportsPanel.vue'
import MembersPanel from './MembersPanel.vue'
const { projectId } = defineProps<{ projectId: string }>()
const api = useAPI()
const project = shallowRef<Project | null>(null)
const error = shallowRef('')
const tab = shallowRef('findings')
const focusedFinding = shallowRef('')
function openImported(id: string) { focusedFinding.value = id; tab.value = 'findings' }
async function load() { try { project.value = await api.json<Project>(`/projects/${projectId}`) } catch(e) { error.value = errorMessage(e) } }
onMounted(load)
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p>
 <template v-if="project">
  <div class="section-heading"><div><p class="eyebrow">PROJECT WORKSPACE</p><h1 class="page-title">{{ project.name }}</h1><p class="muted">{{ project.description }}</p></div><span class="badge">{{ project.role }}</span></div>
  <nav class="tabs" aria-label="Bagian project"><button :aria-current="tab === 'summary' ? 'page' : undefined" @click="tab = 'summary'">Ringkasan</button><button v-if="project.role === 'pentester'" :aria-current="tab === 'reports' ? 'page' : undefined" @click="tab = 'reports'">Laporan PDF</button><button :aria-current="tab === 'findings' ? 'page' : undefined" @click="focusedFinding = ''; tab = 'findings'">Temuan</button><button :aria-current="tab === 'scope' ? 'page' : undefined" @click="tab = 'scope'">Scope aset</button><button :aria-current="tab === 'members' ? 'page' : undefined" @click="tab = 'members'">Anggota</button><button v-if="project.role === 'pentester'" :aria-current="tab === 'imports' ? 'page' : undefined" @click="tab = 'imports'">Imports</button></nav>
  <FindingBoard :initial-finding-id="focusedFinding" v-if="tab === 'findings'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" />
  <ScopePanel v-else-if="tab === 'scope'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" />
  <ImportsPanel v-else-if="tab === 'imports' && project.role === 'pentester'" :project-id="projectId" @open-finding="openImported" />
  <ProjectSummary v-else-if="tab === 'summary'" :project-id="projectId" :pentester="project.role === 'pentester'" />
  <ReportsPanel v-else-if="tab === 'reports' && project.role === 'pentester'" :project-id="projectId" />
  <MembersPanel v-else :project-id="projectId" :editable="project.role === 'pentester'" @changed="load" />
 </template>
 <p v-else-if="!error" role="status">Memuat workspace...</p>
</template>