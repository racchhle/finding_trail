<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels, type Finding, type Page } from './api'
import FindingEditor from './FindingEditor.vue'
import FindingDetail from './FindingDetail.vue'
import { scanTime } from './scanTypes'
const { projectId, editable, initialFindingId = '' } = defineProps<{ projectId: string; editable: boolean; initialFindingId?: string }>()
const api = useAPI()
const findings = shallowRef<Finding[]>([])
const selected = shallowRef(initialFindingId)
const creating = shallowRef(false)
const hasMore = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
const views = { all: 'Semua temuan', priority: 'Prioritas', overdue: 'Terlambat' } as const
const view = shallowRef<keyof typeof views>('all')
async function load(append = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const params = new URLSearchParams({ view: view.value, offset: String(append ? findings.value.length : 0) })
    const page = await api.json<Page<Finding>>(`/projects/${projectId}/findings?${params}`)
    findings.value = append ? [...findings.value, ...page.items] : page.items
    hasMore.value = page.hasMore
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
function changeView(next: keyof typeof views) {
  if (busy.value || view.value === next) return
  view.value = next
  findings.value = []
  hasMore.value = false
  void load()
}
async function saved(id: string) { creating.value = false; selected.value = id; await load() }
onMounted(() => load())
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p>
 <template v-if="creating"><button class="back-link" @click="creating = false">← Batal mencatat temuan</button><FindingEditor :project-id="projectId" @saved="saved" /></template>
 <template v-else-if="selected"><button class="back-link" @click="selected = ''; load()">← Daftar temuan</button><FindingDetail :key="selected" :project-id="projectId" :finding-id="selected" :editable="editable" @changed="load()" @open-finding="selected = $event" /></template>
 <template v-else>
  <header class="find-toolbar">
   <div><h2>Temuan keamanan</h2><p class="muted">{{ editable ? 'Temuan dan status penanganan dalam project ini.' : 'Temuan tervalidasi yang ditugaskan kepadamu.' }}</p></div>
   <button v-if="editable" class="button primary" @click="creating = true">+ Temuan manual</button>
  </header>
  <div class="finding-filters" role="group" aria-label="Tampilan daftar temuan">
   <button v-for="(label, value) in views" :key="value" type="button" class="button secondary"
    :aria-pressed="view === value" :disabled="busy" @click="changeView(value)">{{ label }}</button>
  </div>
  <p v-if="busy" role="status">Memuat temuan…</p>
  <div v-if="!busy && !error && !findings.length" class="surface empty">
   <h3>{{ view === 'overdue' ? 'Tidak ada tindak lanjut yang terlambat' : view === 'priority' ? 'Tidak ada temuan terbuka' : 'Belum ada temuan' }}</h3>
   <p v-if="view === 'all'">{{ editable ? 'Mulai dengan mencatat satu temuan manual pada aset dalam scope.' : 'Belum ada temuan tervalidasi yang ditugaskan kepadamu.' }}</p>
  </div>
  <div v-if="findings.length" class="register">
   <div class="columns column-head" aria-hidden="true"><span>Severity</span><span>Temuan / endpoint</span><span>Status</span></div>
   <ul><li v-for="finding in findings" :key="finding.id">
    <button class="columns finding-row" @click="selected = finding.id">
     <span class="risk-pill" :data-level="finding.severity">{{ finding.severity }}</span>
     <span class="item-main"><strong>{{ finding.title }}</strong><code>{{ finding.endpoint || 'Endpoint belum diisi' }}</code><small v-if="finding.templateId">{{ finding.source }} · {{ finding.templateId }}</small>
      <small v-if="finding.triage">P{{ finding.triage.priority }}<template v-if="finding.followUpDueAt"> · {{ finding.followUpOverdue ? 'Terlambat' : 'Tenggat' }} {{ scanTime(finding.followUpDueAt) }}</template></small></span>
     <span class="status-pill">{{ statusLabels[finding.status] }}</span>
    </button>
   </li></ul>
  </div>

  <button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat temuan lainnya</button>
 </template>
</template>

<style scoped src="./findingBadges.css"></style>
<style scoped>
.find-toolbar{display:flex;align-items:center;justify-content:space-between;gap:1rem;flex-wrap:wrap;margin:0 0 1.4rem}.find-toolbar h2{margin:0;font-size:clamp(1.5rem,3vw,2rem)}.find-toolbar p{margin:.35rem 0 0}
.finding-filters{display:flex;flex-wrap:wrap;gap:.5rem;margin-bottom:1rem}.finding-filters [aria-pressed=true]{border-color:var(--action)}
.register{overflow:hidden;background:var(--panel);border:1px solid var(--border);border-radius:12px;margin-bottom:1rem}.register ul{list-style:none;margin:0;padding:0}.columns{display:grid;grid-template-columns:6rem minmax(0,1fr) minmax(7rem,10rem);align-items:center;gap:1rem;padding:.85rem 1.15rem}.column-head{font-size:.78rem;color:var(--muted);background:#161618}.finding-row{width:100%;color:inherit;border:0;border-top:1px solid #2e2e32;background:transparent;text-align:left;font:inherit;cursor:pointer}.finding-row:hover,.finding-row:focus-visible{background:#1c1c20}.finding-row:focus-visible{outline-offset:-3px}.item-main{display:grid;gap:.25rem;overflow-wrap:anywhere}.item-main code,.item-main small{color:var(--muted);font-size:.77rem}.item-main strong{line-height:1.4}.column-head span:last-child,.finding-row .status-pill{justify-self:end}
@media(max-width:750px){.column-head{display:none}.finding-row{grid-template-columns:1fr auto;gap:.6rem}.finding-row .item-main{grid-row:2;grid-column:1/-1}.finding-row .status-pill{grid-column:2;grid-row:1}}

</style>