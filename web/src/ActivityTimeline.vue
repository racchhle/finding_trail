<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels, type Page } from './api'
import { activityLabels } from './workflowPolicy'
const { path } = defineProps<{path:string}>()
const api = useAPI()
type Activity = {id:string;kind:string;actor:string;fromStatus:string;toStatus:string;note:string;reference:string;criteria:string;assignedTo:string;previousAssignedTo:string;requestId:string;remediationId:string;createdAt:string}
const events = shallowRef<Activity[]>([])
const hasMore = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
async function load(append = false) {
 busy.value = true; error.value = ''
 try { const page = await api.json<Page<Activity>>(`${path}/activity?offset=${append ? events.value.length : 0}`); events.value = append ? [...events.value,...page.items] : page.items; hasMore.value = page.hasMore }
 catch(e) { error.value = errorMessage(e) } finally { busy.value = false }
}
onMounted(() => load())
</script>

<template>
 <section class="surface"><h2>Riwayat perbaikan dan retest</h2><p class="hint">Aktivitas terbaru ditampilkan lebih dahulu. Catatan dan kriteria dari siklus sebelumnya tetap tersimpan.</p><p v-if="busy" role="status">Memuat riwayat...</p><p v-if="error" class="error" role="alert">{{ error }}</p><button v-if="error" class="button secondary" :disabled="busy" @click="load()">Coba muat riwayat</button><p v-if="!busy && !error && !events.length" class="muted">Belum ada aktivitas perbaikan atau retest.</p>
  <ol class="activity-list"><li v-for="event in events" :key="event.id" class="activity-entry"><div class="activity-heading"><strong>{{ activityLabels[event.kind] || event.kind }}</strong><span class="badge" :class="event.kind">{{ statusLabels[event.toStatus] }}</span></div><p class="hint">{{ new Date(event.createdAt).toLocaleString('id-ID') }} / {{ event.actor }}</p><p v-if="event.fromStatus !== event.toStatus" class="hint">{{ statusLabels[event.fromStatus] }} → {{ statusLabels[event.toStatus] }}</p><p v-if="event.note" class="content-text">{{ event.note }}</p><p v-if="event.reference" class="content-text"><strong>Referensi:</strong> {{ event.reference }}</p><p v-if="event.kind === 'assignment'" class="hint content-text">{{ event.previousAssignedTo || 'Belum ditugaskan' }} → {{ event.assignedTo }}</p><details v-if="event.criteria"><summary>{{ event.kind === 'criteria' ? 'Kriteria yang ditetapkan' : 'Salinan kriteria pada siklus ini' }}</summary><pre>{{ event.criteria }}</pre></details></li></ol>
  <button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat riwayat sebelumnya</button>
 </section>
</template>

<style scoped>
.activity-list{list-style:none;padding:0;margin:20px 0 0}.activity-entry{border-left:2px solid var(--border);padding:0 0 28px 22px;margin-left:5px;overflow-wrap:anywhere}.activity-entry:last-child{padding-bottom:4px}.activity-heading{display:flex;justify-content:space-between;align-items:center;gap:16px;flex-wrap:wrap}.activity-entry p{margin:10px 0}.activity-entry summary{font-size:.84rem;color:var(--action);cursor:pointer}.retest_failed{background:#432929;color:#ffd1c5}.retest_passed{background:#233e32;color:#a8e7c9}
</style>