<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import AssessmentSelector from './AssessmentSelector.vue'
import { useAPI, body, errorMessage, statusLabels, type Finding, type Page } from './api'
import { reportSelectionError, type ReportEvidence } from './reportRules'
const { projectId } = defineProps<{ projectId: string }>()
const api = useAPI()
const base = `/projects/${projectId}`
const findings = shallowRef<Finding[]>([])
const hasMore = shallowRef(true)
const loading = shallowRef(false)
const downloading = shallowRef(false)
const evidenceLoading = shallowRef('')
const error = shallowRef('')
const success = shallowRef('')
const findingIds = ref<string[]>([])
const evidenceIds = ref<string[]>([])
const evidence = ref<Record<string, Page<ReportEvidence>>>({})
const reviewed = shallowRef(false)
const assessmentId = ref('')
watch(assessmentId, () => { reviewed.value = false })
const owners = computed(() => Object.fromEntries(Object.entries(evidence.value).flatMap(([fid,page]) => page.items.map(e => [e.id,fid]))))
const selectionError = computed(() => reportSelectionError(findingIds.value,evidenceIds.value,owners.value))
const busy = computed(() => loading.value || downloading.value || !!evidenceLoading.value)
async function loadFindings() {
 loading.value = true; error.value = ''
 try { const page = await api.json<Page<Finding>>(`${base}/findings?limit=50&offset=${findings.value.length}`); findings.value = [...findings.value,...page.items]; hasMore.value = page.hasMore }
 catch(e) { error.value = errorMessage(e) } finally { loading.value = false }
}
function toggleFinding(id: string, event: Event) {
 reviewed.value = false; success.value = ''
 if ((event.target as HTMLInputElement).checked) findingIds.value = [...findingIds.value,id]
 else { findingIds.value = findingIds.value.filter(value => value !== id); evidenceIds.value = evidenceIds.value.filter(eid => owners.value[eid] !== id) }
}
async function loadEvidence(id: string) {
 evidenceLoading.value = id; error.value = ''
 try { const previous = evidence.value[id]?.items || []; const page = await api.json<Page<ReportEvidence>>(`${base}/findings/${id}/report-evidence?limit=50&offset=${previous.length}`); evidence.value[id] = {...page,items:[...previous,...page.items]} }
 catch(e) { error.value = errorMessage(e) } finally { evidenceLoading.value = '' }
}
async function download() {
 if (!reviewed.value || busy.value || selectionError.value) return
 downloading.value = true; error.value = ''; success.value = ''
 try {
  const pdf = await api.blob(`${base}/reports/pdf`,body({findingIds:findingIds.value,evidenceIds:evidenceIds.value,assessmentId:assessmentId.value,reviewed:true}))
  if (pdf.type !== 'application/pdf') throw new Error('Respons laporan bukan PDF. Coba kembali.')
  const url = URL.createObjectURL(pdf)
  const link = document.createElement('a'); link.href = url; link.download = 'findingtrail-report.pdf'; document.body.append(link); link.click(); link.remove(); setTimeout(() => URL.revokeObjectURL(url),1000)
  success.value = 'PDF telah dibuat dan unduhan dimulai.'
 } catch(e) { error.value = errorMessage(e) } finally { downloading.value = false }
}
onMounted(loadFindings)
</script>
<template>
 <section class="surface form-stack">
  <div><p class="eyebrow">REPORTS / PDF</p><h2>Siapkan laporan</h2><p class="muted">Seluruh scope project disertakan. Pilih temuan dan bukti yang akan dibagikan; tidak ada bukti yang dipilih otomatis.</p></div>
  <p class="hint">Laporan mencakup detail temuan, alasan severity, validasi, penugasan, serta seluruh riwayat perbaikan dan retest dari temuan terpilih. Periksa data pribadi sebelum mengekspor. Draft diberi tanda belum divalidasi.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="success" class="success" role="status">{{ success }}</p>
  <p v-if="!findings.length && !loading" class="muted">Belum ada temuan. Anda dapat mengunduh laporan scope saja.</p>
  <ul class="record-list"><li v-for="finding in findings" :key="finding.id">
   <label class="checkbox"><input type="checkbox" :checked="findingIds.includes(finding.id)" :disabled="busy || (!findingIds.includes(finding.id) && findingIds.length >= 50)" @change="toggleFinding(finding.id,$event)" /><span>{{ finding.title }} <span class="badge">{{ finding.severity.toUpperCase() }}</span><br /><span class="hint">{{ statusLabels[finding.status] }} · {{ finding.endpoint || 'Endpoint belum dicatat' }}</span></span></label>
   <div v-if="findingIds.includes(finding.id)" class="report-evidence"><button v-if="!evidence[finding.id]" class="button secondary" :disabled="busy" @click="loadEvidence(finding.id)">Pilih bukti untuk temuan ini</button>
    <template v-else><p v-if="!evidence[finding.id]!.items.length" class="hint">Temuan ini belum memiliki bukti.</p><label v-for="item in evidence[finding.id]!.items" :key="item.id" class="checkbox"><input v-model="evidenceIds" type="checkbox" :value="item.id" :disabled="busy || (!evidenceIds.includes(item.id) && evidenceIds.length >= 50)" @change="reviewed = false; success = ''" /><span>{{ item.title }} <span class="hint">({{ item.kind }})</span></span></label><button v-if="evidence[finding.id]!.hasMore" class="button secondary" :disabled="busy" @click="loadEvidence(finding.id)">Muat bukti berikutnya</button></template>
   </div>
  </li></ul>
  <p v-if="loading || evidenceLoading" role="status">Memuat pilihan laporan...</p><button v-if="hasMore" class="button secondary" :disabled="busy" @click="loadFindings">Muat temuan berikutnya</button>
  <p class="hint">{{ findingIds.length }}/50 temuan · {{ evidenceIds.length }}/50 bukti dipilih. Ringkasan PDF dihitung dari pilihan ini.</p>
  <p v-if="selectionError" class="error" role="alert">{{ selectionError }}</p>
  <AssessmentSelector v-model="assessmentId" :project-id="projectId" :disabled="busy" />
  <p v-if="assessmentId" class="hint">PDF menyertakan aset yang ditambahkan, berubah, atau dikeluarkan dari Scope sejak pembanding, serta perubahan status, severity, dan hasil retest untuk temuan terpilih.</p>
  <label class="checkbox"><input v-model="reviewed" type="checkbox" :disabled="busy" />Saya sudah meninjau scope, isi temuan, riwayat, dan pilihan bukti untuk laporan ini.</label>
  <p class="hint">Batas ekspor: 500 aset, 400 KB teks snapshot, 1.000 entri riwayat, 10 MiB gambar, 12 juta piksel gambar, 150 halaman. Kurangi pilihan jika batas terlampaui.</p>
  <button class="button primary" :disabled="busy || !reviewed || !!selectionError" @click="download">{{ downloading ? 'Membuat PDF...' : 'Unduh laporan PDF' }}</button>
 </section>
</template>
