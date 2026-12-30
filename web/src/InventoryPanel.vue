<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { body, errorMessage, useAPI, type Asset, type Page } from './api'
import { scanStatus, scanTime } from './scanTypes'
import AssetFindings from './AssetFindings.vue'
import ExposureHistory from './ExposureHistory.vue'
import InventoryOwnershipReview from './InventoryOwnershipReview.vue'
import { ownershipLabels, type OwnershipStatus } from './inventoryOwnership'
import AssetScans from './AssetScans.vue'

import InventoryServiceRows, { type AssetRecord as Row } from './InventoryServiceRows.vue'
import ServiceImport from './ServiceImport.vue'
import HttpxImport from './HttpxImport.vue'
import PortReportImport from './PortReportImport.vue'
import InventoryURLs from './InventoryURLs.vue'
import InspectHttpx from './InspectHttpx.vue'
type Observation = { hostname: string; ips: string[]; source: string; firstSeen: string; lastSeen: string }
type Preview = { hostname: string; ips: string[]; before: string[]; version: number; scoped: boolean }
const { projectId, focus } = defineProps<{ projectId: string; focus?: {value:string;environment:string} }>()
const focused = ref(focus)
const emit = defineEmits<{ openMap: [asset: Asset]; openScan: [id: string]; openFinding: [id: string]; prepareScope: [value: string, environment: string] }>()
const api = useAPI()
const base = `/projects/${projectId}/inventory`
const checkingMonitor = ref(false), monitorMessage = ref('')
async function checkMonitor() {
  checkingMonitor.value = true
  monitorMessage.value = ''
  try {
    const response = await fetch('/monitor/certspotter', { credentials: 'omit', cache: 'no-store', signal: AbortSignal.timeout(8000) })
    if (!response.ok) throw new Error()
    const report = await response.json()
    if (report.status !== 'success' || !Array.isArray(report.data?.result)) throw new Error()
    const count = Number(report.data.result[0]?.value?.[1])
    monitorMessage.value = count > 0
      ? `Monitor aktif. Posisi unduhan bertambah pada ${count} log CT dalam 10 menit terakhir.`
      : 'Belum ada bukti pembacaan terbaru. Jika monitor baru dimulai, tunggu dua menit lalu tes lagi.'
  } catch {
    monitorMessage.value = 'Status belum tersedia. Periksa apakah layanan Prometheus lokal berjalan.'
  } finally {
    checkingMonitor.value = false
  }
}
const search = ref(focus?.value ?? ''), query = ref(focus?.value ?? ''), status = ref('all'), offset = ref(0), revision = ref(0)
const ownershipFilter = ref<OwnershipStatus | ''>('')
const ownershipMessage = ref('')
const page = shallowRef<Page<Row> | null>(null), selected = shallowRef<Row | null>(null)
const history = shallowRef<Page<Observation> | null>(null), historyOffset = ref(0)
const error = ref(''), historyError = ref(''), importError = ref(''), message = ref('')
const environment = ref('staging'), input = ref(''), busy = ref(false)
const preview = shallowRef<Preview[] | null>(null)
const limit = 30
const syncMessage = ref('')
const detailTabs = [
  {key:'dns', label:'Riwayat DNS'},
  {key:'web', label:'HTTP & URL'},
  {key:'history', label:'Perubahan paparan'},
  {key:'findings', label:'Temuan'},
  {key:'scans', label:'Scan'}
] as const
const detailTab = ref<typeof detailTabs[number]['key']>('dns')
const detailBack = ref<HTMLButtonElement>()
const inventorySearch = ref<HTMLInputElement>()
const selectedIdentity = computed(() => selected.value ? JSON.stringify([selected.value.environment,selected.value.value,selected.value.asset?.id]) : '')
watch(selectedIdentity, (identity) => {
  detailTab.value = 'dns'
  if (identity) void nextTick(() => detailBack.value?.focus())
})
function backToInventory() {
  if (focused.value) {
    focused.value = undefined
    search.value = ''
    query.value = ''
    revision.value++
  }
  selected.value = null
  syncMessage.value = ''
  void nextTick(() => inventorySearch.value?.focus())
}
function canResolve(row: Row) {
  return row.asset ? ['domain','subdomain'].includes(row.asset.kind) : /^[a-z0-9.-]+\.[a-z][a-z0-9-]*$/i.test(row.value)
}
function openSelectedMap(row: Row) {
  const asset = row.asset ?? row.parent
  if (asset) emit('openMap',asset)
}

watch([environment,input], () => { preview.value = null; message.value = ''; importError.value = '' })
watch([status,query,ownershipFilter], () => { offset.value = 0 }, { flush: 'sync' })
watch([status,query,offset,ownershipFilter,revision], (next, previous, cleanup) => {
  let active = true
  let timer: ReturnType<typeof setTimeout>
  cleanup(() => { active = false; clearTimeout(timer) })
  if (next.slice(0,4).some((v,i) => v !== previous?.[i])) {
    page.value = null
    selected.value = null
  }
  const params = new URLSearchParams({ q: query.value, status: status.value, limit: String(limit), offset: String(offset.value) })
  if (ownershipFilter.value) params.set('ownership', ownershipFilter.value)
  if (focused.value) { params.set('environment',focused.value.environment); params.set('value',focused.value.value) }
  async function refresh() {
    try {
      const result = await api.json<Page<Row>>(`${base}?${params}`)
      if (!active) return
      error.value = ''
      page.value = result
      if (focused.value && !selected.value) selected.value = result.items[0] ?? null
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
function ownershipSaved(status: OwnershipStatus) {
  ownershipMessage.value = 'Keputusan disimpan. ' + ownershipLabels[status] + '.'
  if (ownershipFilter.value && ownershipFilter.value !== status) {
    backToInventory()
    offset.value = 0
  }
  revision.value++
}
watch([selected,historyOffset,revision], async ([row,start], _, cleanup) => {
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
const resolving = ref(false)
async function resolveDNS(row: Row) {
  resolving.value = true
  syncMessage.value = ''
  try {
    const result = await api.json<{ ips: string[] }>(base + '/resolve', body({ hostname: row.value, environment: row.environment }))
    syncMessage.value = row.value + ' · ' + result.ips.join(', ')
    historyOffset.value = 0
    revision.value++
  } catch (e) { syncMessage.value = errorMessage(e) }
  finally { resolving.value = false }
}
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
  <p v-if="ownershipMessage" role="status">{{ ownershipMessage }}</p>
  <div v-show="!selected">
  <section class="surface inventory">
    <div class="section-heading">
      <h2>Inventaris aset</h2>
      <button class="button secondary" :disabled="checkingMonitor" @click="checkMonitor">{{ checkingMonitor ? 'Memeriksa monitor…' : 'Tes monitor Cert Spotter' }}</button>
    </div>
    <p v-if="monitorMessage" role="status">{{ monitorMessage }}</p>
    <form class="filters" @submit.prevent="focused = undefined; query = search.trim(); revision++">
      <label>Cari domain atau IP<input ref="inventorySearch" v-model="search" type="search" maxlength="250"></label>
      <label>Status cakupan<select v-model="status"><option value="all">Semua aset</option><option value="scope">Dalam Scope</option><option value="found">Ditemukan</option></select></label>
      <label>Kepemilikan<select v-model="ownershipFilter">
        <option value="">Semua aset</option>
        <option v-for="(label,value) in ownershipLabels" :key="value" :value="value">{{ label }}</option>
      </select></label>
      <button class="button secondary">Cari</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-else-if="!page" role="status">Memuat inventaris…</p>
    <template v-else>
      <p v-if="!page.items.length">Tidak ada aset yang cocok.</p>
      <div v-else><InventoryServiceRows v-for="row in page.items" :key="JSON.stringify([row.environment,row.value,row.asset?.id])"
        :row="row" :inspection="inspection(row)" @select="historyOffset = 0; syncMessage = ''; ownershipMessage = ''; selected = row" /></div>
      <div v-if="offset || page.hasMore" class="actions">
        <button class="button secondary" :disabled="!offset" @click="offset -= limit">Sebelumnya</button>
        <button class="button secondary" :disabled="!page.hasMore" @click="offset += limit">Berikutnya</button>
      </div>
    </template>
  </section>
  <ServiceImport :project-id="projectId" @saved="offset = 0; revision++" />
  <HttpxImport :project-id="projectId" @saved="offset = 0; revision++" />
  <PortReportImport :project-id="projectId" @saved="offset = 0; revision++" />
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
  </div>
  <section v-if="selected" class="asset-detail" aria-labelledby="asset-detail-title">
    <button ref="detailBack" type="button" class="back-link" @click="backToInventory">← Kembali ke inventaris</button>
    <header class="asset-header">
      <div class="asset-tags">
        <span class="badge">{{ selected.asset ? 'Dalam Scope' : 'Ditemukan' }}</span>
        <span class="badge">{{ selected.environment }}</span>
        <span v-if="selected.asset" class="badge">{{ selected.asset.kind }}</span>
      </div>
      <h2 id="asset-detail-title">{{ selected.value }}</h2>
      <dl class="asset-facts">
        <div><dt>Status pemeriksaan</dt><dd>{{ inspection(selected) }}</dd></div>
        <div><dt>Pertama tercatat</dt><dd>{{ selected.firstSeen ? scanTime(selected.firstSeen) : '—' }}</dd></div>
        <div><dt>Terakhir tercatat</dt><dd>{{ selected.lastSeen ? scanTime(selected.lastSeen) : '—' }}</dd></div>
      </dl>
      <div class="actions">
        <button v-if="selected.asset || selected.parent" type="button" class="button primary" @click="openSelectedMap(selected)">Buka Asset Map</button>
        <button v-if="selected.scanId" type="button" class="button secondary" @click="emit('openScan',selected.scanId)">Buka scan terakhir</button>
      </div>
    </header>
    <InventoryOwnershipReview v-if="selected.ownership" :key="selectedIdentity" :project-id="projectId"
      :hostname="selected.value" :environment="selected.environment" :parent="selected.parent"
      :ownership="selected.ownership" @saved="ownershipSaved" />
    <nav class="asset-nav" aria-label="Bagian detail aset">
      <button v-for="tab in detailTabs" v-show="selected.asset || tab.key === 'dns' || (tab.key === 'web' && canResolve(selected))" :key="tab.key" type="button"
        :aria-current="detailTab === tab.key ? 'page' : undefined" @click="detailTab = tab.key">{{ tab.label }}</button>
    </nav>
    <p v-if="syncMessage" class="asset-message" role="status">{{ syncMessage }}</p>
    <section v-show="detailTab === 'dns'" class="surface dns-panel">
      <div class="dns-heading">
        <h3>Riwayat observasi DNS</h3>
        <button v-if="canResolve(selected)" type="button" class="button secondary" :aria-busy="resolving" :disabled="resolving" @click="resolveDNS(selected)">{{ resolving ? 'Memeriksa DNS…' : 'Perbarui DNS' }}</button>
      </div>
      <p v-if="historyError" class="error" role="alert">{{ historyError }}</p>
      <p v-else-if="!history" role="status">Memuat riwayat…</p>
      <template v-else>
        <p v-if="!history.items.length" class="muted">Belum ada observasi.</p>
        <ol v-else class="dns-list">
          <li v-for="(item,index) in history.items" :key="index">
            <div class="observation-heading"><strong>{{ item.hostname }}</strong><span class="badge">{{ item.source }}</span></div>
            <div v-if="item.ips.length" class="ip-list"><code v-for="(ip,ipIndex) in item.ips" :key="ipIndex">{{ ip }}</code></div>
            <small>{{ scanTime(item.firstSeen) }} hingga {{ scanTime(item.lastSeen) }}</small>
          </li>
        </ol>
        <div v-if="historyOffset || history.hasMore" class="actions">
          <button class="button secondary" :disabled="!historyOffset" @click="historyOffset -= limit">Riwayat sebelumnya</button>
          <button class="button secondary" :disabled="!history.hasMore" @click="historyOffset += limit">Riwayat berikutnya</button>
        </div>
      </template>
    </section>
    <section v-if="!selected.asset && detailTab === 'web'" class="surface">
      <h3>Verifikasi DNS &amp; web</h3>
      <p>Untuk memeriksa layanan web {{ selected.value }}, tambahkan subdomain dan port yang diizinkan ke scope proyek. DNS sudah bisa diperiksa di tab Riwayat DNS.</p>
      <button type="button" class="button primary" @click="emit('prepareScope', selected.value, selected.environment)">Buka formulir scope</button>
    </section>
    <template v-if="selected.asset">
      <div v-show="detailTab === 'web'">
        <InspectHttpx :key="'httpx-'+selected.asset.id" :project-id="projectId" :asset="selected.asset" :network="selected.network" @saved="syncMessage = $event; revision++" />
        <InventoryURLs :key="'urls-'+selected.asset.id" :project-id="projectId" :asset="selected.asset" :network="selected.network" @open-finding="emit('openFinding',$event)" />
      </div>
      <ExposureHistory v-if="detailTab === 'history'" :key="selected.asset.id" :project-id="projectId" :asset-id="selected.asset.id" />
      <div v-show="detailTab === 'findings'">
        <AssetFindings :key="selected.asset.id" :project-id="projectId" :asset-id="selected.asset.id" @open-finding="emit('openFinding',$event)" />
      </div>
      <div v-show="detailTab === 'scans'">
        <AssetScans :key="'scans-'+selected.asset.id" :project-id="projectId" :asset-id="selected.asset.id" @open-scan="emit('openScan',$event)" />
      </div>
    </template>
  </section>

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
.asset-detail { overflow-wrap:anywhere; }
.asset-detail > .back-link { margin-bottom:.9rem; }
.asset-header { padding:clamp(1rem,3vw,1.8rem); background:var(--panel); border:1px solid var(--border); border-radius:14px; }
.asset-tags { display:flex; flex-wrap:wrap; gap:.45rem; }
.asset-header h2 { margin:.7rem 0 1.1rem; font-size:clamp(1.25rem,3vw,2rem); }
.asset-facts { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,10rem),1fr)); gap:.85rem; margin:0 0 1.2rem; }
.asset-facts > div { padding:.65rem .75rem; border:1px solid var(--border); border-radius:8px; background:#0a0a0c; }
.asset-facts dt,.dns-list small { font-size:.76rem; color:var(--muted); }
.asset-facts dd { margin:.28rem 0 0; font-size:.87rem; }
.asset-nav { display:flex; flex-wrap:wrap; gap:.35rem; border-bottom:1px solid var(--border); margin:.75rem 0 1rem; }
.asset-nav button { background:transparent; color:var(--muted); border:0; border-bottom:2px solid transparent; cursor:pointer; font:inherit; padding:.7rem .65rem; }
.asset-nav button:hover { background:#18181b; }
.asset-nav button[aria-current] { color:var(--action); border-bottom-color:var(--action); }
.asset-message { padding:.6rem .8rem; border:1px solid var(--border); border-radius:8px; }
.dns-heading,.observation-heading { display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:.5rem; }
.dns-heading h3 { margin:0; }
.dns-list { list-style:none; padding:0; margin:1rem 0; }
.dns-list li { padding:.75rem .85rem; border-left:2px solid #546475; background:#121215; margin-bottom:.5rem; border-radius:0 8px 8px 0; }
.ip-list { display:flex; flex-wrap:wrap; gap:.4rem; margin:.45rem 0; }
.ip-list code { background:#232328; padding:.2rem .4rem; border-radius:4px; }

</style>
