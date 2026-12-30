<script setup lang="ts">
import CveAssetImpact from './CveAssetImpact.vue'
import CveAdvisories from './CveAdvisories.vue'
import ExposureMap from './ExposureMap.vue'
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels } from './api'
const { projectId, pentester } = defineProps<{ projectId: string; pentester: boolean }>()
type Coverage = { completed: number; active: number; stopped: number; unscanned: number }
type Summary = { total: number; scopeCount: number; coverage: Coverage | null; byStatus: Record<string, number>; bySeverity: Record<string, number> }
const emit = defineEmits<{openFinding: [id: string]; openAsset:[asset:string,environment:string]}>()
const severityFilter = shallowRef('')
const map = shallowRef<InstanceType<typeof ExposureMap>>()
const api = useAPI()
const summary = shallowRef<Summary | null>(null)
const error = shallowRef('')
const busy = shallowRef(false)
async function load() {
 busy.value = true; error.value = ''
 try { summary.value = await api.json<Summary>(`/projects/${projectId}/summary`) }
 catch(e) { error.value = errorMessage(e) } finally { busy.value = false }
}
onMounted(load)
</script>
<template>
 <div class="summary-layout"><section class="surface">
  <div class="section-heading"><div><h2>Ringkasan project</h2><p class="muted">{{ pentester ? 'Seluruh temuan project.' : 'Hanya temuan yang ditugaskan kepada Anda; draft tidak ditampilkan.' }}</p></div><button class="button secondary" :disabled="busy" @click="load(); map?.refresh()">Perbarui ringkasan</button></div>
  <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memuat ringkasan...</p>
  <template v-if="summary"><div class="report-metrics"><div><strong>{{ summary.total }}</strong><span>Temuan terlihat</span></div><div><strong>{{ summary.scopeCount }}</strong><span>Aset dalam scope project</span></div></div>
   <div class="severity-strip" aria-label="Filter temuan berdasarkan severity">
    <button v-for="level in ['critical','high','medium','low','info']" :key="level" :data-level="level" :aria-pressed="severityFilter === level" @click="severityFilter = severityFilter === level ? '' : level">
     <span>{{ level }}</span><strong>{{ summary.bySeverity[level] || 0 }}</strong>
    </button>
   </div>
   <p class="hint">Termasuk draft dan temuan ditutup. False positive dikecualikan dari severity.</p>
   <ExposureMap ref="map" :project-id="projectId" :severity="severityFilter" @clear="severityFilter=''" @open-finding="emit('openFinding',$event)" />
   <section v-if="pentester && summary.coverage">
     <h3>Cakupan scan HTTP baseline</h3>
     <p class="hint">Setiap aset Scope dihitung satu kali berdasarkan pekerjaan scan terakhir yang menargetkannya.</p>
     <dl class="report-counts">
       <div><dt>Selesai</dt><dd>{{ summary.coverage.completed }}</dd></div>
       <div><dt>Antre atau berjalan</dt><dd>{{ summary.coverage.active }}</dd></div>
       <div><dt>Tidak tuntas (tidak lengkap, gagal, atau dibatalkan)</dt><dd>{{ summary.coverage.stopped }}</dd></div>
       <div><dt>Belum ada scan</dt><dd>{{ summary.coverage.unscanned }}</dd></div>
     </dl>
   </section>
   <div><div><h3>Status</h3><dl class="report-counts"><div v-for="(label,status) in statusLabels" :key="status"><dt>{{ label }}</dt><dd>{{ summary.byStatus[status] || 0 }}</dd></div></dl></div></div>
  </template>
 </section>
 <div class="summary-widgets">
  <CveAdvisories />
  <slot />
  <CveAssetImpact v-if="pentester" :key="projectId" :project-id="projectId" @open-asset="(asset,env) => emit('openAsset',asset,env)" />
 </div></div>
</template>

<style scoped>
.summary-layout{display:grid;grid-template-columns:minmax(0,1fr);gap:1rem;align-items:start}
.summary-widgets{display:grid;gap:1rem;min-width:0}
.summary-layout>.surface{min-width:0;margin:0}
@media(min-width:1180px){.summary-layout{grid-template-columns:minmax(0,1fr) minmax(320px,380px)}}
.severity-strip{display:grid;grid-template-columns:repeat(auto-fit,minmax(6rem,1fr));gap:.65rem;margin-top:1rem}
.severity-strip button{--tone:#87c6ba;display:flex;align-items:center;justify-content:space-between;gap:.5rem;background:#171719;color:inherit;border:1px solid var(--border);border-top:3px solid var(--tone);padding:.85rem;border-radius:8px;cursor:pointer}
.severity-strip button:is(:hover,:focus-visible,[aria-pressed=true]){border-color:var(--tone)}
.severity-strip span{text-transform:capitalize}.severity-strip strong{font-size:1.4rem}.severity-strip [data-level=critical]{--tone:#f18b9b}.severity-strip [data-level=high]{--tone:#eaa77c}.severity-strip [data-level=medium]{--tone:#e2ca80}.severity-strip [data-level=low]{--tone:#82b1cf}
</style>