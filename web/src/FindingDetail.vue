<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, statusLabels, type Finding, type Page } from './api'
import FindingEditor from './FindingEditor.vue'
import FindingLinks from './FindingLinks.vue'
import EvidencePanel from './EvidencePanel.vue'
import WorkflowPanel from './WorkflowPanel.vue'
import { criticalityLabels, exposureLabels } from './findingTriage'
import { scanTime } from './scanTypes'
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
const section = shallowRef('overview')
const sections = computed(() => [
 {key:'overview',label:'Ringkasan'},
 ...(finding.value && !['draft','false_positive'].includes(finding.value.status) ? [{key:'workflow',label:'Perbaikan & retest'}] : []),
 {key:'evidence',label:'Bukti & relasi'}, {key:'validation',label:'Validasi'}
])
const narrative = [
 {key:'description',label:'Kondisi'}, {key:'impact',label:'Dampak'},
 {key:'recommendation',label:'Rekomendasi'}, {key:'ratingReason',label:'Alasan severity'}
] as const

onMounted(load)
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memproses temuan...</p>
 <template v-if="finding">
  <template v-if="editing"><button class="back-link" @click="editing = false">Batal mengubah draf</button><FindingEditor :project-id="projectId" :finding="finding" @saved="updated" /></template>
  <template v-else>
   <header class="case-head">
    <div class="case-meta"><span class="risk-pill" :data-level="finding.severity">{{ finding.severity }}</span><span class="status-pill">{{ statusLabels[finding.status] }}</span>
     <button v-if="editable && finding.status === 'draft'" class="button secondary edit" @click="editing=true">Ubah draf</button></div>
    <h1>{{ finding.title }}</h1>
    <dl class="case-facts"><div><dt>Endpoint</dt><dd><code>{{ finding.endpoint || 'Belum diisi' }}</code></dd></div><div><dt>Developer</dt><dd>{{ finding.assignedTo || 'Belum ditugaskan' }}</dd></div>
     <div v-if="finding.triage"><dt>Prioritas tindak lanjut</dt><dd>P{{ finding.triage.priority }} · Skor {{ finding.triage.score }}</dd></div>
     <div v-if="finding.followUpDueAt"><dt>{{ finding.followUpOverdue ? 'Tenggat terlewati' : 'Tenggat tindak lanjut' }}</dt><dd>{{ scanTime(finding.followUpDueAt) }}</dd></div></dl>
   </header>
   <nav class="case-nav" aria-label="Bagian detail temuan">
    <button v-for="item in sections" :key="item.key" :aria-current="section===item.key ? 'page' : undefined" @click="section=item.key">{{ item.label }}</button>
   </nav>
   <section v-show="section==='overview'" class="case-notes">
    <article v-for="item in narrative" :key="item.key"><h2>{{item.label}}</h2><p class="content-text">{{ finding[item.key] || 'Belum diisi' }}</p></article>
    <div v-if="finding.triage" class="provenance"><h2>Dasar prioritas</h2><dl class="case-facts">
     <div><dt>Kekritisan</dt><dd>{{ criticalityLabels[finding.triage.criticality] }}</dd></div>
     <div><dt>Keterpaparan</dt><dd>{{ exposureLabels[finding.triage.exposure] }}</dd></div>
     <div><dt>Environment</dt><dd>{{ finding.triage.environment }}</dd></div>
     <div><dt>Keyakinan sumber</dt><dd>{{ finding.triage.confidence || 'Belum tercatat' }}</dd></div>
     <div><dt>Bukti yang ditinjau</dt><dd>{{ finding.triage.reviewedEvidence ? 'Ada' : 'Belum tercatat' }}</dd></div>
    </dl></div>
    <div class="provenance"><h2>Dasar penilaian</h2><dl class="case-facts">
     <div><dt>Rating sumber</dt><dd>{{ finding.sourceSeverity || 'Input manual' }}</dd></div>
     <div><dt>Rating katalog</dt><dd>{{ finding.catalogSeverity || 'Bergantung konteks / manual' }}</dd></div>
     <div><dt>Rating akhir</dt><dd>{{finding.severity}}</dd></div>
    </dl><p v-if="finding.templateId" class="hint content-text">Sumber: {{finding.source}} · ID aturan: {{finding.templateId}}<br>Target yang dilaporkan: {{finding.sourceEndpoint}}</p></div>
   </section>

   <div v-show="section === 'workflow'"><WorkflowPanel v-if="finding.status !== 'draft' && finding.status !== 'false_positive'" :key="finding.workflowVersion" :project-id="projectId" :finding="finding" :pentester="editable" :loading="busy" @changed="updated" /></div>
   <div v-show="section === 'evidence'"><div class="two-columns"><FindingLinks v-for="kind in (['assets', 'findings'] as const)" :key="kind" :kind="kind" :project-id="projectId" :finding-id="findingId" :editable="editable" @open-finding="emit('openFinding', $event)" /></div>
   <EvidencePanel :project-id="projectId" :finding-id="findingId" :editable="editable && finding.status === 'draft'" /></div>
   <div v-show="section === 'validation'" class="two-columns"><section class="surface"><h2>Riwayat validasi</h2><p v-if="!history.length" class="muted">Draf ini belum divalidasi.</p><ul class="record-list"><li v-for="entry in history" :key="entry.id"><strong>{{ statusLabels[entry.decision] }}</strong><p class="content-text">{{ entry.note }}</p><span class="hint">{{ new Date(entry.createdAt).toLocaleString('id-ID') }} · {{ entry.actor }}</span></li></ul></section><form v-if="editable && finding.status === 'draft'" class="surface form-stack" @submit.prevent="validate"><h2>Validasi pentester</h2><p class="hint">Konfirmasi memerlukan kondisi, dampak, rekomendasi, dan developer. Jika draf belum punya developer, sistem menggunakan penanggung jawab aset dan menetapkan tenggat saat konfirmasi. High/Critical memerlukan bukti dan alasan severity. Catatan validasi wajib diisi untuk setiap keputusan.</p><label>Keputusan<select v-model="decision.decision"><option value="confirmed">Terkonfirmasi</option><option value="false_positive">False positive</option></select></label><label>Catatan validasi / dampak teramati<textarea v-model="decision.note" required maxlength="4000" /></label><button class="button primary" :disabled="busy">Simpan keputusan</button></form></div>
  </template>
 </template>
</template>

<style scoped src="./findingBadges.css"></style>
<style scoped>
.case-head{border:1px solid var(--border);border-radius:12px;background:var(--panel);padding:clamp(1rem,3vw,2rem)}.case-meta{display:flex;gap:.6rem;align-items:center;flex-wrap:wrap}.edit{margin-left:auto;padding:.45rem .8rem}.case-head h1{font-size:clamp(1.6rem,3vw,2.25rem);line-height:1.18;letter-spacing:-.035em;margin:1rem 0}
.case-facts{margin:0;display:flex;gap:.8rem 2rem;flex-wrap:wrap}.case-facts div{min-width:0}.case-facts dt{color:var(--muted);font-size:.76rem}.case-facts dd{margin:.25rem 0 0;font-size:.87rem;overflow-wrap:anywhere}
.case-nav{display:flex;flex-wrap:wrap;gap:.2rem;border-bottom:1px solid var(--border);margin:.85rem 0 1.1rem}.case-nav button{font:inherit;font-size:.88rem;color:var(--muted);background:transparent;border:0;border-bottom:2px solid transparent;padding:.75rem .85rem;cursor:pointer}.case-nav button[aria-current]{border-color:#eeeef0;color:#fff}.case-nav button:hover{background:#171719}
.case-notes{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));border:1px solid var(--border);border-radius:12px;background:var(--panel);overflow:hidden}.case-notes article,.provenance{padding:1.2rem;border-bottom:1px solid var(--border)}.case-notes article:nth-child(odd){border-right:1px solid var(--border)}.case-notes h2{font-size:1rem;margin:0 0 .6rem}.case-notes p{font-size:.9rem;overflow-wrap:anywhere;margin:0;color:#d4d4d9}.provenance{grid-column:1/-1;border:0}.provenance p{margin-top:.8rem}
@media(max-width:700px){.case-notes{grid-template-columns:1fr}.case-notes article:nth-child(odd){border-right:0}.case-nav button{padding:.6rem}}

</style>