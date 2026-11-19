<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { body, errorMessage, useAPI, type Asset, type Page } from './api'
import { scanStatus, scanTime } from './scanTypes'
import AssetFindings from './AssetFindings.vue'
import AssetScans from './AssetScans.vue'

import InventoryServiceRows, { type AssetRecord as Row } from './InventoryServiceRows.vue'
import ServiceImport from './ServiceImport.vue'
import HttpxImport from './HttpxImport.vue'
import InspectHttpx from './InspectHttpx.vue'
type Observation = { hostname: string; ips: string[]; source: string; firstSeen: string; lastSeen: string }
type Preview = { hostname: string; ips: string[]; before: string[]; version: number; scoped: boolean }
const { projectId } = defineProps<{ projectId: string }>()
const emit = defineEmits<{ openMap: [asset: Asset]; openScan: [id: string]; openFinding: [id: string] }>()
const api = useAPI()
const base = `/projects/${projectId}/inventory`
const search = ref(''), query = ref(''), status = ref('all'), offset = ref(0), revision = ref(0)
const page = shallowRef<Page<Row> | null>(null), selected = shallowRef<Row | null>(null)
const history = shallowRef<Page<Observation> | null>(null), historyOffset = ref(0)
const error = ref(''), historyError = ref(''), importError = ref(''), message = ref('')
const environment = ref('staging'), input = ref(''), busy = ref(false)
const preview = shallowRef<Preview[] | null>(null)
const limit = 30
const syncing = ref(false), syncMessage = ref(''), syncError = ref('')
const choosingDomain = ref(false), loadingDomains = ref(false)
const domains = shallowRef<Asset[]>([]), chosenDomain = ref('')
async function openCertificates() {
  choosingDomain.value = true
  loadingDomains.value = true
  domains.value = []
  chosenDomain.value = ''
  syncError.value = ''
  syncMessage.value = ''
  try {
    const options: Asset[] = []
    let start = 0
    while (true) {
      const result = await api.json<Page<Asset>>(`/projects/${projectId}/assets?limit=100&offset=${start}`)
      options.push(...result.items.filter(asset => ['domain','subdomain'].includes(asset.kind)))
      if (!result.hasMore) break
      start += result.items.length
    }
    domains.value = options
    chosenDomain.value = options.find(asset => asset.id === selected.value?.asset?.id)?.id ?? options[0]?.id ?? ''
  } catch (e) { syncError.value = errorMessage(e); choosingDomain.value = false }
  finally { loadingDomains.value = false }
}
function syncChosenDomain() {
  const asset = domains.value.find(item => item.id === chosenDomain.value)
  if (asset) syncCertificates(asset)
}
async function syncCertificates(asset: Asset) {
  if (syncing.value) return
  syncing.value = true
  syncMessage.value = ''
  syncError.value = ''
  try {
    const result = await api.json<{total: number; added: number}>(`/projects/${projectId}/assets/${asset.id}/certificates`, { method: 'POST', signal: AbortSignal.timeout(45000) })
    syncMessage.value = `${asset.value} · ${result.total} subdomain dari crt.sh, ${result.added} baru pertama tercatat dari sumber ini.`
    choosingDomain.value = false
    revision.value++
  } catch (e) { syncError.value = errorMessage(e) }
  finally { syncing.value = false }
}
watch([environment,input], () => { preview.value = null; message.value = ''; importError.value = '' })
watch([status,query], () => { offset.value = 0 }, { flush: 'sync' })
watch([status,query,offset,revision], (next, previous, cleanup) => {
  let active = true
  let timer: ReturnType<typeof setTimeout>
  cleanup(() => { active = false; clearTimeout(timer) })
  if (next.slice(0,3).some((v,i) => v !== previous?.[i])) {
    page.value = null
    selected.value = null
  }
  const params = new URLSearchParams({ q: query.value, status: status.value, limit: String(limit), offset: String(offset.value) })
  async function refresh() {
    try {
      const result = await api.json<Page<Row>>(`${base}?${params}`)
      if (!active) return
      error.value = ''
      page.value = result
      const old = selected.value
      if (old) {
        const updated = result.items.find(r => r.value === old.value && r.environment === old.environment && r.asset?.id === old.asset?.id) ?? null
        if (JSON.stringify(updated) !== JSON.stringify(old)) selected.value = updated
      }
    } catch (e) { if (active) error.value = errorMessage(e) }
    if (active) {
      const running = page.value?.items.some(r => r.scanStatus === 'running' || r.scanStatus === 'queued')
      timer = setTimeout(refresh, running ? 3000 : 15000)
    }
  }
  void refresh()
}, { immediate: true })
watch([selected,historyOffset], async ([row,start], _, cleanup) => {
  let active = true
  cleanup(() => { active = false })
  history.value = null
  historyError.value = ''
  if (!row) return
  try {
    const params = new URLSearchParams({ environment: row.environment, value: row.value, limit: String(limit), offset: String(start) })
    const result = await api.json<Page<Observation>>(`${base}/history?${params}`)
    if (active) history.value = result
  } catch (e) { if (active) historyError.value = errorMessage(e) }
})
async function importDNS(save: boolean) {
  if (busy.value || (save && !preview.value)) return
  busy.value = true
  importError.value = ''
  message.value = ''
  try {
    const versions = Object.fromEntries((preview.value ?? []).map(row => [row.hostname,row.version]))
    const result = await api.json<{items: Preview[]}>(base + (save ? '/import' : '/preview'),
      body({ environment: environment.value, text: input.value, versions }))
    if (save) {
      preview.value = null
      message.value = `Observasi DNS untuk ${result.items.length} domain disimpan.`
      offset.value = 0
      revision.value++
    } else preview.value = result.items
  } catch (e) { preview.value = null; importError.value = errorMessage(e) }
  finally { busy.value = false }
}
function inspection(row: Row) {
  if (!row.asset) return 'Di luar Scope'
  if (!row.scanStatus) return 'Belum diperiksa'
  if (row.scanStatus === 'completed') return row.hasResults ? 'Selesai dengan temuan' : 'Selesai tanpa temuan'
  return scanStatus[row.scanStatus] || row.scanStatus
}
</script>

<template>
  <section class="surface inventory">
    <div class="section-heading">
      <h2>Inventaris aset</h2>
      <button class="button secondary" :disabled="syncing || loadingDomains" :aria-expanded="choosingDomain" @click="openCertificates">Ambil subdomain dari crt.sh</button>
    </div>
    <form v-if="choosingDomain" class="filters" @submit.prevent="syncChosenDomain">
      <p v-if="loadingDomains" role="status">Memuat domain dalam scope…</p>
      <label v-else-if="domains.length">Domain dalam scope
        <select v-model="chosenDomain" :disabled="syncing">
          <option v-for="asset in domains" :key="asset.id" :value="asset.id">{{ asset.value }} · {{ asset.environment }}</option>
        </select>
      </label>
      <p v-else>Tambahkan domain atau subdomain di menu Scope aset untuk mengambil data sertifikat.</p>
      <button v-if="domains.length" class="button primary" :disabled="syncing">{{ syncing ? 'Menghubungi crt.sh…' : 'Ambil subdomain' }}</button>
      <button class="button secondary" type="button" :disabled="syncing || loadingDomains" @click="choosingDomain = false">Tutup</button>
    </form>
    <p v-if="syncMessage" role="status">{{ syncMessage }}</p>
    <p v-if="syncError" class="error" role="alert">{{ syncError }}</p>
    <form class="filters" @submit.prevent="query = search.trim(); revision++">
      <label>Cari domain atau IP<input v-model="search" type="search" maxlength="250"></label>
      <label>Status cakupan<select v-model="status"><option value="all">Semua aset</option><option value="scope">Dalam Scope</option><option value="found">Ditemukan</option></select></label>
      <button class="button secondary">Cari</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-else-if="!page" role="status">Memuat inventaris…</p>
    <template v-else>
      <p v-if="!page.items.length">Tidak ada aset yang cocok.</p>
      <div v-else><InventoryServiceRows v-for="row in page.items" :key="JSON.stringify([row.environment,row.value,row.asset?.id])"
        :row="row" :inspection="inspection(row)" @select="historyOffset = 0; selected = row" /></div>
      <div v-if="offset || page.hasMore" class="actions">
        <button class="button secondary" :disabled="!offset" @click="offset -= limit">Sebelumnya</button>
        <button class="button secondary" :disabled="!page.hasMore" @click="offset += limit">Berikutnya</button>
      </div>
    </template>
  </section>
  <section v-if="selected" class="surface inventory">
    <h3>Riwayat · {{ selected.value }}</h3>
    <p v-if="selected.firstSeen" class="hint">Pertama tercatat {{ scanTime(selected.firstSeen) }} · Terakhir tercatat {{ scanTime(selected.lastSeen) }}</p>
    <p v-if="historyError" class="error" role="alert">{{ historyError }}</p>
    <p v-else-if="!history" role="status">Memuat riwayat…</p>
    <template v-else>
      <p v-if="!history.items.length">Belum ada observasi.</p>
      <ul class="record-list"><li v-for="(item,index) in history.items" :key="index">
        <strong>{{ item.hostname }}<template v-if="item.ips.length"> → {{ item.ips.join(', ') }}</template></strong>
        <small>{{ item.source }} · {{ scanTime(item.firstSeen) }} hingga {{ scanTime(item.lastSeen) }}</small>
      </li></ul>
      <div v-if="historyOffset || history.hasMore" class="actions">
        <button class="button secondary" :disabled="!historyOffset" @click="historyOffset -= limit">Riwayat sebelumnya</button>
        <button class="button secondary" :disabled="!history.hasMore" @click="historyOffset += limit">Riwayat berikutnya</button>
      </div>
    </template>
    <div class="actions">
    <button v-if="selected.asset && ['domain','subdomain'].includes(selected.asset.kind)" class="button secondary" :disabled="syncing" @click="syncCertificates(selected.asset)">{{ syncing ? 'Menghubungi crt.sh…' : 'Ambil subdomain dari crt.sh' }}</button>
    <button v-if="selected.scanId" class="button secondary" @click="emit('openScan',selected.scanId)">Buka scan terakhir</button>
    <button v-if="selected.asset" class="button secondary" @click="emit('openMap',selected.asset)">Buka Asset Map</button>
    <button v-else-if="selected.parent" class="button secondary" @click="emit('openMap',selected.parent)">Buka peta {{ selected.parent.value }}</button>
    </div>
    <InspectHttpx v-if="selected.asset" :key="'httpx-'+selected.asset.id" :project-id="projectId" :asset="selected.asset" :network="selected.network" @saved="syncMessage = $event; revision++" />
    <AssetFindings v-if="selected.asset" :key="selected.asset.id" :project-id="projectId" :asset-id="selected.asset.id"
      @open-finding="emit('openFinding', $event)" />
    <AssetScans v-if="selected.asset" :key="'scans-'+selected.asset.id" :project-id="projectId" :asset-id="selected.asset.id"
      @open-scan="emit('openScan',$event)" />
  </section>
  <ServiceImport :project-id="projectId" @saved="offset = 0; revision++" />
  <HttpxImport :project-id="projectId" @saved="offset = 0; revision++" />
  <details class="surface inventory"><summary>Impor inventaris DNS</summary>
    <form class="form-stack" @submit.prevent="importDNS(false)">
      <label>Environment<input v-model="environment" required maxlength="80" :disabled="busy"></label>
      <label>Domain dan IP<textarea v-model="input" required maxlength="55000" :disabled="busy" placeholder="api.example.test 192.0.2.15"></textarea></label>
      <p class="hint">Satu pasangan per baris, maksimal 250 baris. Sertakan semua IP saat ini untuk setiap domain yang diimpor. Domain lain tetap memakai catatan terakhirnya.</p>
      <button class="button secondary" :disabled="busy">Pratinjau impor</button>
    </form>
    <p v-if="importError" class="error" role="alert">{{ importError }}</p>
    <p v-if="message" role="status">{{ message }}</p>
    <template v-if="preview">
      <ul class="record-list"><li v-for="row in preview" :key="row.hostname">
        <strong>{{ row.hostname }} · {{ row.scoped ? 'Dalam Scope' : 'Ditemukan' }}</strong>
        <span>{{ !row.version ? 'Observasi pertama' : row.ips.join() === row.before.join() ? 'Relasi sudah dikenal' : 'Relasi berubah' }}</span>
        <small v-if="row.before.length">Sebelumnya · {{ row.before.join(', ') }}</small><span>Hasil impor · {{ row.ips.join(', ') }}</span>
      </li></ul>
      <button class="button primary" :disabled="busy" @click="importDNS(true)">Simpan observasi</button>
    </template>
  </details>
</template>

<style scoped>
.filters { display:flex; flex-wrap:wrap; gap:.75rem; align-items:end; }
.filters label:first-child { flex:1 1 15rem; }
.scroll { overflow-x:auto; margin-block:1rem; }
table { width:100%; border-collapse:collapse; font-size:.88rem; }
td,th { padding:.7rem; text-align:left; border-bottom:1px solid var(--border); }
td small { display:block; color:var(--muted); }
.back-link { margin:0 0 .2rem; overflow-wrap:anywhere; text-align:left; }
.inventory { overflow-wrap:anywhere; }
summary { cursor:pointer; font-weight:650; }
details form { margin-top:1rem; }
</style>
