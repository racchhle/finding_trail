<script setup lang="ts">
import { computed, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, statusLabels, type Finding } from './api'
import { workflowCapabilities } from './workflowPolicy'
import AssignmentPanel from './AssignmentPanel.vue'
import ActivityTimeline from './ActivityTimeline.vue'
const { projectId, finding, pentester, loading = false } = defineProps<{projectId:string;finding:Finding;pentester:boolean;loading?:boolean}>()
const emit = defineEmits<{changed:[]}>()
const api = useAPI()
const path = `/projects/${projectId}/findings/${finding.id}`
const capabilities = computed(() => workflowCapabilities(pentester,finding.status))
const pendingAction = shallowRef('')
const assignmentPending = shallowRef(false)
const blocked = computed(() => Boolean(pendingAction.value) || assignmentPending.value || loading)
const error = shallowRef('')
const criteria = reactive({criteria:finding.retestCriteria})
const fix = reactive({note:'',reference:''})
const request = reactive({note:'',criteriaAccepted:false})
const result = reactive({outcome:'failed',note:''})
async function act(suffix:string,payload:Record<string,unknown>,method='POST') {
 pendingAction.value = suffix; error.value = ''
 try { await api.json(path+suffix,{...body({...payload,expectedVersion:finding.workflowVersion}),method}); emit('changed') }
 catch(e) { error.value = errorMessage(e) } finally { pendingAction.value = '' }
}
</script>

<template>
 <section class="surface"><div class="section-heading"><h2>Perbaikan dan retest</h2><span class="badge">{{ statusLabels[finding.status] }}</span></div><p v-if="finding.status === 'closed'" class="success" role="status">Temuan ditutup setelah retest lulus<span v-if="finding.closedAt"> pada {{ new Date(finding.closedAt).toLocaleString('id-ID') }}</span>.</p><p v-else-if="finding.status === 'ready_for_retest'" class="muted">Permintaan retest sedang menunggu pemeriksaan pentester.</p><h3>Kriteria retest</h3><p class="content-text">{{ finding.retestCriteria || 'Pentester belum menetapkan kriteria retest.' }}</p><p class="hint">Setiap permintaan dan hasil retest menyimpan salinan kriterianya. Hasil gagal kembali ke Dalam Perbaikan; hasil lulus menutup temuan.</p><p v-if="error" class="error" role="alert">{{ error }}</p><button v-if="error" class="button secondary" :disabled="blocked" @click="emit('changed')">Muat ulang detail</button></section>
 <div v-if="capabilities.assign || capabilities.criteria" class="two-columns">
  <AssignmentPanel v-if="capabilities.assign" :project-id="projectId" :finding="finding" :disabled="blocked" @busy="assignmentPending = $event" @changed="emit('changed')" />
  <form v-if="capabilities.criteria" class="surface form-stack" @submit.prevent="act('/retest-criteria',criteria,'PUT')"><h2>Tetapkan kriteria retest</h2><label>Kriteria keberhasilan<textarea v-model="criteria.criteria" required maxlength="8000" rows="6" :disabled="blocked" placeholder="Langkah yang akan diuji ulang dan hasil yang harus teramati agar perbaikan dinyatakan lulus." /></label><p class="hint">Developer harus membaca dan menyetujui kriteria ini saat meminta retest.</p><button class="button primary" :aria-busy="pendingAction === '/retest-criteria'" :disabled="blocked || !criteria.criteria.trim() || criteria.criteria.trim() === finding.retestCriteria">Simpan kriteria</button></form>
 </div>
 <div v-if="capabilities.remediate || capabilities.request" class="two-columns">
  <form v-if="capabilities.remediate" class="surface form-stack" @submit.prevent="act('/remediations',fix)"><h2>Catat perbaikan</h2><p class="hint">Catatan pertama memulai status Dalam Perbaikan. Setelah retest gagal atau penugasan berubah, simpan catatan perbaikan baru sebelum meminta retest lagi.</p><label>Perubahan yang dilakukan<textarea v-model="fix.note" required maxlength="16000" rows="6" :disabled="blocked" /></label><label>Referensi commit, PR, atau build<input v-model="fix.reference" maxlength="2000" :disabled="blocked" placeholder="PR #42 / build staging 2026-11-11" /></label><button class="button primary" :disabled="blocked">Simpan catatan perbaikan</button></form>
  <form v-if="capabilities.request" class="surface form-stack" @submit.prevent="act('/retest-requests',request)"><h2>Minta retest</h2><label>Catatan kesiapan pengujian<textarea v-model="request.note" required maxlength="4000" :disabled="blocked" placeholder="Jelaskan environment/build yang siap diuji dan hal yang perlu diperhatikan pentester." /></label><label class="checkbox"><input v-model="request.criteriaAccepted" type="checkbox" required :disabled="blocked || !finding.retestCriteria" />Saya sudah membaca kriteria retest di atas dan perbaikan terbaru siap diuji berdasarkan kriteria tersebut.</label><p v-if="!finding.retestCriteria" class="hint">Minta pentester menetapkan kriteria retest terlebih dahulu.</p><button class="button primary" :disabled="blocked || !request.criteriaAccepted || !finding.retestCriteria">Kirim permintaan retest</button></form>
 </div>
 <form v-if="capabilities.retest" class="surface form-stack" @submit.prevent="act('/retests',{...result,requestId:finding.activeRetestId})"><h2>Hasil retest pentester</h2><p class="hint">Nilai berdasarkan kriteria yang disepakati dan catat observasi pengujian. Kedua hasil, baik gagal maupun lulus, akan tetap tersimpan.</p><label>Keputusan<select v-model="result.outcome" :disabled="blocked"><option value="failed">Gagal - kembalikan ke developer</option><option value="passed">Lulus - tutup temuan</option></select></label><label>Observasi dan hasil pengujian ulang<textarea v-model="result.note" required maxlength="16000" rows="6" :disabled="blocked" /></label><button class="button primary" :disabled="blocked">{{ result.outcome === 'passed' ? 'Tutup temuan setelah retest lulus' : 'Kembalikan ke developer' }}</button></form>
 <ActivityTimeline :path="path" />
</template>