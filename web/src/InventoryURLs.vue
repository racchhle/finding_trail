<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { body, errorMessage, useAPI, type Asset, type Page } from './api'
import { readURLReport, type ImportedPage } from './urlImport'
import URLEvidence from './URLEvidence.vue'
import InterfaceExposure from './InterfaceExposure.vue'
import FindingEditor from './FindingEditor.vue'
import type { AssetRecord } from './InventoryServiceRows.vue'
import type { HTTPObservation } from './interfaceExposure'
const { projectId, asset, network } = defineProps<{ projectId:string; asset:Asset; network:AssetRecord['network'] }>()
const emit = defineEmits<{ openFinding: [id: string] }>()
const api = useAPI()
const base = `/projects/${projectId}/assets/${asset.id}/urls`
type Row = { id:string; url:string; title:string; status:number|null; sources:string[]; lastSeen:string }
const source = ref<'Sitemap'|'Crawler'>('Sitemap'), file = ref<File>()
const draft = ref<ImportedPage[]>([]), reviewed = ref(false), busy = ref(false)
const rows = ref<Row[]>([]), more = ref(false), selected = ref<Row>(), message = ref(''), error = ref('')
const loading = ref(false)
const evidence = ref<HTMLDivElement>()
const draftFinding = ref<{ title: string; endpoint: string }>()
const observations = computed<HTTPObservation[]>(() => [
  ...rows.value.map(row => ({ ...row, evidenceId: row.id })),
  ...network.map(row => ({
    url: row.origin, title: row.details?.title || '', status: row.details?.status ?? null,
    lastSeen: row.observedAt, sources: row.source ? [row.source] : [],
  })),
])
async function openEvidence(id: string) {
  selected.value = rows.value.find(row => row.id === id)
  await nextTick()
  evidence.value?.focus()
}
function openDraft(candidate: { title: string; url: string }) {
  draftFinding.value = { title: candidate.title.slice(0,200), endpoint: candidate.url }
}
function invalidate(){draft.value=[]; reviewed.value=false; message.value=''; error.value=''}
async function load(append=false){
  if (loading.value) return
  loading.value = true
  try {
    const page = await api.json<Page<Row>>(base+'?offset='+(append?rows.value.length:0))
    rows.value=append?[...rows.value,...page.items]:page.items; more.value=page.hasMore
  } catch(e){error.value=errorMessage(e)} finally {loading.value=false}
}
onMounted(()=>load())
async function preview(){
  if (!file.value) return
  invalidate(); busy.value=true
  try {
    if(file.value.size>4*1024*1024) throw new Error('Batas file 4 MiB.')
    const result=readURLReport(await file.value.text(),source.value)
    draft.value=result.pages
    message.value=`${result.pages.length} URL dapat ditinjau · ${result.skipped} entri dilewati.`
  } catch(e){error.value=errorMessage(e)} finally {busy.value=false}
}
async function save(){
  if(busy.value || loading.value || !reviewed.value || !draft.value.length) return
  busy.value=true; error.value=''
  try {
    const result=await api.json<{saved:number;skipped:number}>(base,body({source:source.value,pages:draft.value,reviewed:true}))
    invalidate(); message.value=`${result.saved} observasi diproses · ${result.skipped} URL di luar cakupan atau tidak valid dilewati.`
    await load()
  } catch(e){error.value=errorMessage(e)} finally {busy.value=false}
}
</script>
<template>
  <section v-if="draftFinding">
    <button type="button" class="back-link" @click="draftFinding=undefined">← Kembali ke observasi</button>
    <FindingEditor :project-id="projectId" :initial-asset="asset" :initial-title="draftFinding.title" :initial-endpoint="draftFinding.endpoint"
      @saved="emit('openFinding',$event)" />
  </section>
  <template v-else>
  <InterfaceExposure :observations="observations" :has-more="more" :loading="loading" @evidence="openEvidence" @draft="openDraft" />
  <section><h4>Inventaris URL</h4>
    <ul class="record-list"><li v-for="row in rows" :key="row.id">
      <button type="button" class="button secondary" @click="openEvidence(row.id)">{{ row.url }}</button>
      <small>{{ row.sources.join(' · ') }} {{ row.status ? ' · HTTP '+row.status : '' }} {{ row.title }}</small>
    </li></ul>
    <button v-if="more" class="button secondary" :disabled="loading || busy" @click="load(true)">Muat URL lainnya</button>
    <div v-if="selected" ref="evidence" tabindex="-1">
      <URLEvidence :key="selected.id" :path="base+'/'+selected.id+'/evidence'" :url="selected.url" />
    </div>
    <details><summary>Impor sitemap atau laporan crawler</summary>
      <form class="form-stack" @submit.prevent="preview">
        <label>Format<select v-model="source" :disabled="busy" @change="invalidate"><option>Sitemap</option><option>Crawler</option></select></label>
        <label>{{ source==='Sitemap'?'Sitemap XML (urlset)':'Crawler JSONL (Katana atau kolom url)' }}<input type="file" required :disabled="busy" @change="file=($event.target as HTMLInputElement).files?.[0];invalidate()" /></label>
        <button class="button secondary" :disabled="busy || !file">Pratinjau URL</button>
      </form>
      <form v-if="draft.length" class="form-stack" @submit.prevent="save">
        <p>Tinjau path dan judul untuk menghapus token atau data pribadi. Query dan fragmen sudah dibuang.</p>
        <div v-for="(row,i) in draft" :key="i" class="form-grid">
          <label>URL<input v-model="row.url" required maxlength="1800" :disabled="busy" @input="reviewed=false" /></label>
          <label>Judul<input v-model="row.title" maxlength="512" :disabled="busy" @input="reviewed=false" /></label>
          <button type="button" class="button secondary" :disabled="busy" @click="draft.splice(i,1); reviewed=false">Lewati</button>
        </div>
        <label><input v-model="reviewed" type="checkbox" required /> Saya sudah memeriksa dan menyamarkan data sensitif.</label>
        <button class="button primary" :disabled="!reviewed || busy || loading">Simpan URL</button>
      </form>
    </details>
    <p v-if="message" role="status">{{message}}</p><p v-if="error" role="alert">{{error}}</p>
  </section>
  </template>
</template>
