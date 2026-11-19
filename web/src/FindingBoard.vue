<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels, type Finding, type Page } from './api'
import FindingEditor from './FindingEditor.vue'
import FindingDetail from './FindingDetail.vue'
const { projectId, editable, initialFindingId = '' } = defineProps<{ projectId: string; editable: boolean; initialFindingId?: string }>()
const api = useAPI()
const findings = shallowRef<Finding[]>([])
const selected = shallowRef(initialFindingId)
const creating = shallowRef(false)
const hasMore = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
async function load(append = false) { busy.value = true; error.value = ''; try { const page = await api.json<Page<Finding>>(`/projects/${projectId}/findings?offset=${append ? findings.value.length : 0}`); findings.value = append ? [...findings.value,...page.items] : page.items; hasMore.value = page.hasMore } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
async function saved(id: string) { creating.value = false; selected.value = id; await load() }
onMounted(() => load())
</script>

<template>
 <p v-if="error" class="error" role="alert">{{ error }}</p>
 <template v-if="creating"><button class="back-link" @click="creating = false">← Batal mencatat temuan</button><FindingEditor :project-id="projectId" @saved="saved" /></template>
 <template v-else-if="selected"><button class="back-link" @click="selected = ''; load()">← Daftar temuan</button><FindingDetail :key="selected" :project-id="projectId" :finding-id="selected" :editable="editable" @changed="load()" @open-finding="selected = $event" /></template>
 <template v-else>
  <div class="section-heading"><div><h2>Temuan keamanan</h2><p class="muted">{{ editable ? 'Catat temuan, tinjau bukti, lalu validasi sebelum diteruskan ke developer.' : 'Temuan tervalidasi yang ditugaskan kepadamu.' }}</p></div><button v-if="editable" class="button primary" @click="creating = true">+ Temuan manual</button></div>
  <p v-if="busy" role="status">Memuat temuan...</p><div v-if="!busy && !findings.length" class="surface empty"><h3>Belum ada temuan</h3><p>{{ editable ? 'Mulai dengan mencatat satu temuan manual pada aset dalam scope.' : 'Belum ada temuan tervalidasi yang ditugaskan kepadamu.' }}</p></div>
  <ul class="finding-list"><li v-for="finding in findings" :key="finding.id"><button class="finding-row" @click="selected = finding.id"><div><span class="badge" :class="finding.severity">{{ finding.severity }}</span><h3>{{ finding.title }}</h3><span v-if="finding.source === 'nuclei'" class="hint">Nuclei · {{ finding.templateId }}</span><span class="muted">{{ finding.endpoint || 'Endpoint belum diisi' }}</span></div><span class="badge">{{ statusLabels[finding.status] }}</span></button></li></ul>
  <button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat temuan lainnya</button>
 </template>
</template>

<style scoped>
.finding-list{list-style:none;padding:0}.finding-row{width:100%;display:flex;align-items:center;justify-content:space-between;gap:20px;text-align:left;padding:22px 24px;background:var(--panel);border:1px solid var(--border);border-radius:12px;margin-bottom:12px;color:inherit;font:inherit;cursor:pointer;overflow-wrap:anywhere}.finding-row:hover{border-color:var(--green)}.finding-row>div{min-width:0}.finding-row h3{margin:12px 0}.critical,.high{background:#432929;color:#ffd1c5}.medium{background:#3b3020;color:#f1cd8a}
</style>