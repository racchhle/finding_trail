<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, type Asset, type Project } from './api'
import ProjectSummary from './ProjectSummary.vue'
import RiskDashboard from './RiskDashboard.vue'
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
const scenarios = {
  access: { label: 'Kontrol akses', title: 'Validasi kontrol akses', asset: 'API akun demo', goal: 'Verifikasi bahwa pengguna hanya dapat melihat data akun miliknya.' },
  xss: { label: 'Cross-site scripting (XSS)', title: 'Tampilan hasil pencarian', asset: 'Halaman pencarian demo', goal: 'Tinjau apakah halaman menampilkan masukan pengguna sebagai teks pada hasil pencarian.' },
  sql: { label: 'SQL injection', title: 'Parameter pencarian produk', asset: 'API katalog demo', goal: 'Tinjau apakah kueri pencarian produk menggunakan parameter terikat untuk nilai masukan.' },
}
const targetDomain = shallowRef('')
const scenarioType = shallowRef<keyof typeof scenarios>('access')
const inventoryFocus = shallowRef<{value:string;environment:string}>()
const scopeDraft = shallowRef<{value:string;environment:string}>()
function prepareScope(value: string, environment: string) {
  scopeDraft.value = {value, environment}
  tab.value = 'scope'
}
function openInventory(value:string,environment:string){inventoryFocus.value={value,environment};tab.value='inventory'}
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
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'inventory' ? 'page' : undefined" @click="inventoryFocus=undefined;tab = 'inventory'">Inventaris aset</button>
   <button :aria-current="tab === 'summary' ? 'page' : undefined" @click="tab = 'summary'">Ringkasan</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'scans' ? 'page' : undefined" @click="tab !== 'scans' && openScan()">Scan</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'eksploitasi' ? 'page' : undefined" @click="tab = 'eksploitasi'">Eksploitasi</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'asset-map' ? 'page' : undefined" @click="tab = 'asset-map'">Asset Map</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'reports' ? 'page' : undefined" @click="tab = 'reports'">Laporan PDF</button>
   <button :aria-current="tab === 'findings' ? 'page' : undefined" @click="focusedFinding = ''; tab = 'findings'">Temuan</button>
   <button :aria-current="tab === 'scope' ? 'page' : undefined" @click="scopeDraft = undefined; tab = 'scope'">Scope aset</button>
   <button :aria-current="tab === 'members' ? 'page' : undefined" @click="tab = 'members'">Anggota</button>
   <button v-if="project.role === 'pentester'" :aria-current="tab === 'imports' ? 'page' : undefined" @click="tab = 'imports'">Imports</button>
  </nav>
  <div class="project-content">
  <FindingBoard :initial-finding-id="focusedFinding" v-if="tab === 'findings'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" />
  <InventoryPanel v-else-if="tab === 'inventory' && project.role === 'pentester'" :project-id="projectId" :focus="inventoryFocus"
   @open-map="openMap" @open-scan="openScan" @open-finding="openImported" @prepare-scope="prepareScope" />
  <section v-else-if="tab === 'eksploitasi' && project.role === 'pentester'" class="exploit-preview" aria-labelledby="eksploitasi-title">
   <header class="section-heading">
    <div><h2 id="eksploitasi-title">Eksploitasi</h2><p class="muted">Rencana validasi dan catatan hasil pengujian per aset.</p></div>
    <span class="badge">Pratinjau UI</span>
   </header>
   <label>Domain target
    <input v-model.trim="targetDomain" type="text" inputmode="url" autocapitalize="none" :spellcheck="false" maxlength="253" placeholder="contoh.test" />
   </label>
   <label>Jenis pengujian
    <select v-model="scenarioType">
     <option v-for="(scenario, key) in scenarios" :key="key" :value="key">{{ scenario.label }}</option>
    </select>
   </label>
   <article class="scenario">
    <header><h3>{{ scenarios[scenarioType].title }}</h3><span class="badge">Contoh skenario</span></header>
    <dl>
     <div v-if="targetDomain"><dt>Domain target</dt><dd style="overflow-wrap: anywhere">{{ targetDomain }}</dd></div>
     <div><dt>Aset</dt><dd>{{ scenarios[scenarioType].asset }}</dd></div>
     <div><dt>Lingkungan</dt><dd>Staging</dd></div>
     <div><dt>Status</dt><dd>Dalam perencanaan</dd></div>
    </dl>
    <details><summary>Detail skenario</summary>
     <p><strong>Tujuan</strong><br />{{ scenarios[scenarioType].goal }}</p>
     <p><strong>Hasil pengujian</strong><br />Belum ada bukti atau hasil yang dicatat.</p>
    </details>
   </article>
  </section>
  <ScansPanel v-else-if="tab === 'scans' && project.role === 'pentester'" :key="projectId" :project-id="projectId"
   :initial-asset="scanAsset" :initial-job-id="focusedScan" @open-finding="openImported" @open-map="openMap" />
  <AssetMapPanel v-else-if="tab === 'asset-map' && project.role === 'pentester'" :key="projectId" :project-id="projectId"
   v-model:asset="mapAsset" @open-finding="openImported" @open-scan="openScan" @prepare-scan="openScan('', $event)" />
  <ScopePanel v-else-if="tab === 'scope'" :key="projectId + project.role" :project-id="projectId" :editable="project.role === 'pentester'" :draft="scopeDraft" @open-inventory="openInventory" />
  <ImportsPanel v-else-if="tab === 'imports' && project.role === 'pentester'" :project-id="projectId" @open-finding="openImported" />
  <ProjectSummary @open-asset="openInventory" v-else-if="tab === 'summary'" @open-finding="openImported" :project-id="projectId" :pentester="project.role === 'pentester'">
   <RiskDashboard v-if="project.role === 'pentester'" :key="projectId" :project-id="projectId" @open-finding="openImported" @open-asset="openInventory" /></ProjectSummary>
  <ReportsPanel v-else-if="tab === 'reports' && project.role === 'pentester'" :project-id="projectId" />
  <MembersPanel v-else :project-id="projectId" :editable="project.role === 'pentester'" @changed="load" />
  </div>
  </div>
 </template>
 <p v-else-if="!error" role="status">Memuat workspace...</p>
</template>

<style scoped>
.exploit-preview { display: grid; gap: 1rem; }
.scenario { background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: clamp(1rem, 3vw, 1.5rem); }
.scenario header { display: flex; align-items: center; flex-wrap: wrap; justify-content: space-between; gap: .75rem; }
.scenario h3 { margin: 0; }
.scenario dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: 1rem; margin: 1.5rem 0; }
.scenario dt { font-size: .85rem; color: var(--muted); }
.scenario dd { margin: .35rem 0 0; }
.scenario details { border-top: 1px solid var(--border); padding-top: 1rem; }
.scenario summary { cursor: pointer; }
.project-console { display: grid; grid-template-columns: 11rem minmax(0, 1fr); align-items: start; gap: 1.5rem; }
.project-content { min-width: 0; }
.tabs { position: sticky; top: 1rem; flex-direction: column; gap: 3px; margin: 0; padding: .5rem; background: var(--panel); border: 1px solid var(--border); border-radius: 10px; }
.tabs button { text-align: left; padding: .7rem .85rem; border: 0; border-radius: 5px; }
.tabs button:hover { background: #1e1e21; }
.tabs button[aria-current] { background: #27272b; box-shadow: inset 3px 0 var(--action); }
@media (max-width: 820px) {
 .project-console { grid-template-columns: minmax(0, 1fr); gap: 1rem; }
 .tabs { position: static; flex-direction: row; }
 .tabs button[aria-current] { box-shadow: inset 0 -2px var(--action); }
}
</style>
