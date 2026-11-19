<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, type Asset, type Project } from './api'
import ProjectSummary from './ProjectSummary.vue'
import ReportsPanel from './ReportsPanel.vue'
import ScopePanel from './ScopePanel.vue'
import FindingBoard from './FindingBoard.vue'
import ImportsPanel from './ImportsPanel.vue'
import MembersPanel from './MembersPanel.vue'
import ScansPanel from './ScansPanel.vue'
import AssetMapPanel from './AssetMapPanel.vue'
import InventoryPanel from './InventoryPanel.vue'
const { projectId } = defineProps<{ projectId: string }>()
const api = useAPI()
const project = shallowRef<Project | null>(null)
const error = shallowRef('')
const tab = shallowRef('summary')
const focusedFinding = shallowRef('')
const mapAsset = shallowRef<Asset | null>(null)
const focusedScan = shallowRef('')
const scanAsset = shallowRef<Asset>()
function openImported(id: string) { focusedFinding.value = id; tab.value = 'findings' }
function openScan(id = '', asset?: Asset) {
  focusedScan.value = id
  scanAsset.value = asset
  tab.value = 'scans'
}
function openMap(asset: Asset) {
  mapAsset.value = asset
  tab.value = 'asset-map'
}
async function load() { try { project.value = await api.json<Project>(`/projects/${projectId}`) } catch(e) { error.value = errorMessage(e) } }
onMounted(load)
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p>
 <template v-if="project">
  <div class="section-heading"><div><p class="eyebrow">PROJECT WORKSPACE</p><h1 class="page-title">{{ project.name }}</h1><p class="muted">{{ project.description }}</p></div><span class="badge">{{ project.role }}</span></div>
  <div class="project-console">
  <nav class="tabs" aria-label="Bagian project">
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'inventory' ? 'page' : undefined" @click="tab = 'inventory'">Inventaris aset</button>
   <button :aria-current="tab === 'summary' ? 'page' : undefined" @click="tab = 'summary'">Ringkasan</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'scans' ? 'page' : undefined" @click="tab !== 'scans' && openScan()">Scan</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'asset-map' ? 'page' : undefined" @click="tab = 'asset-map'">Asset Map</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'reports' ? 'page' : undefined" @click="tab = 'reports'">Laporan PDF</button>
   <button :aria-current="tab === 'findings' ? 'page' : undefined" @click="focusedFinding = ''; tab = 'findings'">Temuan</button>
   <button :aria-current="tab === 'scope' ? 'page' : undefined" @click="tab = 'scope'">Scope aset</button>
   <button :aria-current="tab === 'members' ? 'page' : undefined" @click="tab = 'members'">Anggota</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'imports' ? 'page' : undefined" @click="tab = 'imports'">Imports</button>
  </nav>
  <div class="project-content">
  <FindingBoard :initial-finding-id="focusedFinding" v-if="tab === 'findings'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" />
  <InventoryPanel v-else-if="tab === 'inventory' && project.role === 'pentester'" :project-id="projectId"
   @open-map="openMap" @open-scan="openScan" @open-finding="openImported" />
  <ScansPanel v-else-if="tab === 'scans' && project.role === 'pentester'" :key="projectId" :project-id="projectId"
   :initial-asset="scanAsset" :initial-job-id="focusedScan" @open-finding="openImported" @open-map="openMap" />
  <AssetMapPanel v-else-if="tab === 'asset-map' && project.role === 'pentester'" :key="projectId" :project-id="projectId"
   v-model:asset="mapAsset" @open-finding="openImported" @open-scan="openScan" @prepare-scan="openScan('', $event)" />
  <ScopePanel v-else-if="tab === 'scope'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" />
  <ImportsPanel v-else-if="tab === 'imports' && project.role === 'pentester'" :project-id="projectId" @open-finding="openImported" />
  <ProjectSummary v-else-if="tab === 'summary'" :project-id="projectId" :pentester="project.role === 'pentester'" />
  <ReportsPanel v-else-if="tab === 'reports' && project.role === 'pentester'" :project-id="projectId" />
  <MembersPanel v-else :project-id="projectId" :editable="project.role === 'pentester'" @changed="load" />
  </div>
  </div>
 </template>
 <p v-else-if="!error" role="status">Memuat workspace...</p>
</template>

<style scoped>
.project-console { display: grid; grid-template-columns: 11rem minmax(0, 1fr); align-items: start; gap: 1.5rem; }
.project-content { min-width: 0; }
.tabs { position: sticky; top: 1rem; flex-direction: column; gap: 3px; margin: 0; padding: .5rem; background: var(--panel); border: 1px solid var(--border); border-radius: 10px; }
.tabs button { text-align: left; padding: .7rem .85rem; border: 0; border-radius: 5px; }
.tabs button:hover { background: #213032; }
.tabs button[aria-current] { background: #253d36; box-shadow: inset 3px 0 var(--green); }
@media (max-width: 820px) {
 .project-console { grid-template-columns: minmax(0, 1fr); gap: 1rem; }
 .tabs { position: static; flex-direction: row; }
 .tabs button[aria-current] { box-shadow: inset 0 -2px var(--green); }
}
</style>
