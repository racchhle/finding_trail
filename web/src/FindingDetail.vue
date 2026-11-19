<script setup lang="ts">
import { onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, statusLabels, type Finding, type Page } from './api'
import FindingEditor from './FindingEditor.vue'
import FindingLinks from './FindingLinks.vue'
import EvidencePanel from './EvidencePanel.vue'
import WorkflowPanel from './WorkflowPanel.vue'
const { projectId, findingId, editable } = defineProps<{projectId:string;findingId:string;editable:boolean}>()
const emit = defineEmits<{changed:[]; openFinding:[id:string]}>()
const api = useAPI()
type Validation = {id:string;decision:string;note:string;actor:string;createdAt:string}
const finding = shallowRef<Finding | null>(null)
const history = shallowRef<Validation[]>([])
const error = shallowRef('')
const busy = shallowRef(false)
const editing = shallowRef(false)
const decision = reactive({decision:'confirmed',note:''})
const path = `/projects/${projectId}/findings/${findingId}`
async function load() { busy.value = true; error.value = ''; try { const [f,h] = await Promise.all([api.json<Finding>(path),api.json<Page<Validation>>(path+'/validations')]); finding.value = f; history.value = h.items } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
async function updated() { editing.value = false; await load(); emit('changed') }
async function validate() { busy.value = true; error.value = ''; try { await api.json(path+'/validations',body(decision)); decision.note = ''; await updated() } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
onMounted(load)
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memproses temuan...</p>
 <template v-if="finding">
  <template v-if="editing"><button class="back-link" @click="editing = false">Batal mengubah draf</button><FindingEditor :project-id="projectId" :finding="finding" @saved="updated" /></template>
  <template v-else>
   <section class="surface"><div class="section-heading"><div><span class="badge">{{ finding.severity }} · {{ statusLabels[finding.status] }}</span><h1 class="page-title">{{ finding.title }}</h1><code class="content-text">{{ finding.endpoint }}</code></div><button v-if="editable && finding.status === 'draft'" class="button secondary" @click="editing = true">Ubah draf</button></div><div class="form-grid"><div><h3>Kondisi</h3><p class="content-text">{{ finding.description || 'Belum diisi' }}</p><h3>Dampak</h3><p class="content-text">{{ finding.impact || 'Belum diisi' }}</p></div><div><h3>Rekomendasi</h3><p class="content-text">{{ finding.recommendation || 'Belum diisi' }}</p><h3>Alasan severity</h3><p class="content-text">{{ finding.ratingReason || 'Belum diisi' }}</p></div></div><p v-if="finding.source === 'nuclei'" class="hint content-text">Sumber: Nuclei · Template: {{ finding.templateId }}<br />Target yang dilaporkan: {{ finding.sourceEndpoint }}</p><p class="hint">Rating sumber: {{ finding.sourceSeverity || 'Tidak ada (input manual)' }} · Katalog: {{ finding.catalogSeverity || 'Bergantung konteks / manual' }} · Rating akhir: {{ finding.severity }}</p><p class="hint">Developer: {{ finding.assignedTo || 'Belum ditugaskan' }}</p></section>
   <WorkflowPanel v-if="finding.status !== 'draft' && finding.status !== 'false_positive'" :key="finding.workflowVersion" :project-id="projectId" :finding="finding" :pentester="editable" :loading="busy" @changed="updated" />
   <div class="two-columns"><FindingLinks v-for="kind in (['assets', 'findings'] as const)" :key="kind" :kind="kind" :project-id="projectId" :finding-id="findingId" :editable="editable" @open-finding="emit('openFinding', $event)" /></div>
   <EvidencePanel :project-id="projectId" :finding-id="findingId" :editable="editable && finding.status === 'draft'" />
   <div class="two-columns"><section class="surface"><h2>Riwayat validasi</h2><p v-if="!history.length" class="muted">Draf ini belum divalidasi.</p><ul class="record-list"><li v-for="entry in history" :key="entry.id"><strong>{{ statusLabels[entry.decision] }}</strong><p class="content-text">{{ entry.note }}</p><span class="hint">{{ new Date(entry.createdAt).toLocaleString('id-ID') }} · {{ entry.actor }}</span></li></ul></section><form v-if="editable && finding.status === 'draft'" class="surface form-stack" @submit.prevent="validate"><h2>Validasi pentester</h2><p class="hint">Konfirmasi memerlukan kondisi, dampak, rekomendasi, dan developer. High/Critical juga memerlukan bukti dan alasan severity. False positive wajib disertai alasan.</p><label>Keputusan<select v-model="decision.decision"><option value="confirmed">Terkonfirmasi</option><option value="false_positive">False positive</option></select></label><label>Catatan validasi / dampak teramati<textarea v-model="decision.note" required maxlength="4000" /></label><button class="button primary" :disabled="busy">Simpan keputusan</button></form></div>
  </template>
 </template>
</template>
