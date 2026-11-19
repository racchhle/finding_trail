<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels } from './api'
const { projectId, pentester } = defineProps<{ projectId: string; pentester: boolean }>()
type Coverage = { completed: number; active: number; stopped: number; unscanned: number }
type Summary = { total: number; scopeCount: number; coverage: Coverage | null; byStatus: Record<string, number>; bySeverity: Record<string, number> }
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
 <section class="surface">
  <div class="section-heading"><div><h2>Ringkasan project</h2><p class="muted">{{ pentester ? 'Seluruh temuan project.' : 'Hanya temuan yang ditugaskan kepada Anda; draft tidak ditampilkan.' }}</p></div><button class="button secondary" :disabled="busy" @click="load">Perbarui ringkasan</button></div>
  <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memuat ringkasan...</p>
  <template v-if="summary"><div class="report-metrics"><div><strong>{{ summary.total }}</strong><span>Temuan terlihat</span></div><div><strong>{{ summary.scopeCount }}</strong><span>Aset dalam scope project</span></div></div>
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
   <div class="two-columns"><div><h3>Severity</h3><dl class="report-counts"><div v-for="severity in ['critical','high','medium','low','info']" :key="severity"><dt>{{ severity.toUpperCase() }}</dt><dd>{{ summary.bySeverity[severity] || 0 }}</dd></div></dl><p class="hint">Termasuk draft dan temuan ditutup. False positive dikecualikan dari severity.</p></div><div><h3>Status</h3><dl class="report-counts"><div v-for="(label,status) in statusLabels" :key="status"><dt>{{ label }}</dt><dd>{{ summary.byStatus[status] || 0 }}</dd></div></dl></div></div>
  </template>
 </section>
</template>
