<script setup lang="ts">
import { computed, onMounted, shallowRef, watch } from 'vue'
import { body, errorMessage, statusLabels, useAPI, type Asset, type Page } from './api'
import { scanStatus, scanTime } from './scanTypes'
import SubdomainChildren from './SubdomainChildren.vue'

type Observation = {
  kind: 'observation'
  assetId: string
  assetValue: string
  ip: string
  origin: string
  observedAt: string
  scanId: string | null
  scanStatus: string | null
  scanHasFindings: boolean
}
type Finding = { kind: 'finding'; id: string; title: string; severity: string; status: string }
type Subdomain = { kind: 'subdomain'; hostname: string; observedAt: string; source: string }
type Entry = Observation | Finding | Subdomain

const { projectId } = defineProps<{ projectId: string }>()
const asset = defineModel<Asset | null>('asset', { required: true })
const emit = defineEmits<{ prepareScan: [asset: Asset]; openScan: [id: string]; openFinding: [id: string] }>()
const api = useAPI()
const base = `/projects/${projectId}/assets`
const assets = shallowRef<Asset[]>([])
const entries = shallowRef<Entry[]>([])
const assetMore = shallowRef(false)
const mapMore = shallowRef(false)
const loadingAssets = shallowRef(false)
const loading = shallowRef(false)
const saving = shallowRef(false)
const assetError = shallowRef('')
const mapError = shallowRef('')
const importError = shallowRef('')
const importStatus = shallowRef('')
const ipInput = shallowRef('')
const view = shallowRef<'graph' | 'list'>('graph')
const selection = shallowRef<{ key: string; label: string; entries: Entry[] } | null>(null)
const revision = shallowRef(0)
const offset = shallowRef(0)
const syncBusy = shallowRef(false), syncNote = shallowRef(''), syncError = shallowRef('')
async function fetchSubdomains() {
  const id = asset.value?.id
  if (!id || syncBusy.value) return
  syncBusy.value = true
  syncNote.value = ''; syncError.value = ''
  try {
    const result = await api.json<{total:number;added:number}>(`${base}/${id}/certificates`,{method:'POST', signal: AbortSignal.timeout(45000)})
    if (asset.value?.id === id) {
      syncNote.value = `${result.total} subdomain dari crt.sh · ${result.added} baru.`
      revision.value++
    }
  } catch (e) { if (asset.value?.id === id) syncError.value = errorMessage(e) }
  finally { syncBusy.value = false }
}

const choices = computed(() => {
  const current = asset.value
  return current && !assets.value.some(a => a.id === current.id) ? [current, ...assets.value] : assets.value
})
const findings = computed(() => entries.value.filter((entry): entry is Finding => entry.kind === 'finding'))
const serviceCount = computed(() => entries.value.filter(entry => entry.kind === 'observation' && entry.origin).length)
const branches = computed(() => {
  const target = asset.value
  if (!target) return []
  const groups = new Map<string, { key: string; label: string; root: boolean; observations: Observation[] }>()
  for (const entry of entries.value) {
    if (entry.kind !== 'observation') continue
    const isIP = target.kind === 'ip'
    const key = isIP ? entry.assetValue : entry.ip
    let branch = groups.get(key)
    if (!branch) {
      branch = { key, label: isIP ? entry.assetValue : entry.ip, root: isIP && entry.assetId === target.id, observations: [] }
      groups.set(key, branch)
    }
    branch.observations.push(entry)
  }
  return [...groups.values()]
})

async function loadAssets() {
  loadingAssets.value = true
  assetError.value = ''
  try {
    const page = await api.json<Page<Asset>>(`${base}?limit=100&offset=${assets.value.length}`)
    assets.value = [...assets.value, ...page.items]
    assetMore.value = page.hasMore
    if (!asset.value) asset.value = page.items[0] ?? null
  } catch (error) {
    assetError.value = errorMessage(error)
  } finally {
    loadingAssets.value = false
  }
}

watch(() => asset.value?.id, () => {
  syncNote.value = ''; syncError.value = ''
  offset.value = 0
  ipInput.value = ''
  importError.value = ''
  importStatus.value = ''
}, { flush: 'sync' })

watch([() => asset.value?.id, revision, offset], async ([id, , start], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  entries.value = []
  selection.value = null
  mapMore.value = false
  mapError.value = ''
  if (!id) return
  loading.value = true
  try {
    const page = await api.json<Page<Entry>>(`${base}/${id}/map?offset=${start}`)
    if (current) {
      entries.value = page.items
      mapMore.value = page.hasMore
    }
  } catch (error) {
    if (current) mapError.value = errorMessage(error)
  } finally {
    if (current) loading.value = false
  }
}, { immediate: true })

async function importIPs() {
  const target = asset.value
  if (!target) return
  saving.value = true
  importError.value = ''
  importStatus.value = ''
  try {
    const ips = ipInput.value.trim().split(/[\s,]+/).filter(Boolean)
    const result = await api.json<{ count: number }>(`${base}/${target.id}/map`, body({ ips }))
    ipInput.value = ''
    importStatus.value = `${result.count} alamat IP disimpan.`
    offset.value = 0
    revision.value++
  } catch (error) {
    importError.value = errorMessage(error)
  } finally {
    saving.value = false
  }
}

function entryKey(entry: Entry) {
  if (entry.kind === 'subdomain') return 'subdomain/' + entry.hostname
  return entry.kind === 'finding' ? entry.id : `${entry.assetId}/${entry.ip}/${entry.origin}`
}

function entryLabel(entry: Entry) {
  if (entry.kind === 'subdomain') return entry.hostname
  if (entry.kind === 'finding') return entry.title
  return entry.origin || (asset.value?.kind === 'ip' ? entry.assetValue : entry.ip)
}

function childDomain(entry: Observation) {
  return asset.value?.kind !== 'ip' && entry.assetId.startsWith('dns/') && entry.assetValue !== asset.value?.value
}

function select(key: string, label: string, records: Entry[]) {
  selection.value = { key, label, entries: records }
}

onMounted(loadAssets)
</script>

<template>
  <section class="map-workspace" aria-labelledby="asset-map-title">
    <div class="map-page-heading">
      <div><h2 id="asset-map-title" class="map-page-title">Asset Map</h2><p class="muted">Telusuri relasi aset, layanan, dan temuan.</p></div>
      <button v-if="asset" class="button secondary" :aria-busy="loading" :disabled="loading || saving" @click="revision++">Perbarui</button>
    </div>
    <p v-if="assetError" class="error" role="alert">{{ assetError }}</p>
    <button v-if="assetError && !choices.length" class="button secondary" @click="loadAssets">Coba lagi</button>
    <p v-if="loadingAssets" role="status">Memuat aset Scope…</p>
    <p v-else-if="!assets.length && !asset && !assetError" class="muted">Tambahkan domain atau IP di tab Scope aset.</p>
    <div v-if="choices.length" class="map-controls">
      <label>Aset Scope
        <select v-model="asset" :disabled="saving">
          <option v-for="item in choices" :key="item.id" :value="item">{{ item.value }} · {{ item.environment }}</option>
        </select>
      </label>
      <button v-if="assetMore || assetError" class="button secondary" :disabled="loadingAssets || saving" @click="loadAssets">Muat aset lainnya</button>
      <button v-if="asset" class="button primary" :disabled="saving" @click="emit('prepareScan', asset)">Siapkan scan HTTP</button>
    </div>

    <template v-if="asset">
      <p v-if="mapError" class="error" role="alert">{{ mapError }}</p>
      <p v-if="loading" role="status">Memuat peta aset…</p>
      <div v-else-if="!mapError" class="map-layout">
        <div class="map-panel">
          <div class="map-toolbar">
            <div>
              <h3>Topologi aset</h3>
              <p v-if="offset || mapMore" class="hint">Ringkasan halaman ini</p>
            </div>
            <div class="map-views" role="group" aria-label="Tampilan peta">
              <button class="button secondary" :aria-pressed="view === 'graph'" @click="view = 'graph'">Grafik</button>
              <button class="button secondary" :aria-pressed="view === 'list'" @click="view = 'list'">Daftar</button>
            </div>
          </div>
          <dl class="map-metrics">
            <div><dt>{{ asset.kind === 'ip' ? 'Domain terkait' : 'IP terkait' }}</dt><dd>{{ branches.filter(branch => !branch.root).length }}</dd></div>
            <div><dt>Observasi layanan</dt><dd>{{ serviceCount }}</dd></div>
            <div><dt>Temuan</dt><dd>{{ findings.length }}</dd></div>
          </dl>
          <div v-if="view === 'graph'" class="map-canvas" tabindex="0" role="region" aria-label="Topologi aset">
            <button class="map-node map-root" :aria-pressed="!selection" @click="selection = null">
              <small>Aset Scope · {{ asset.kind }}</small>
              <strong>{{ asset.value }}</strong>
            </button>
            <p v-if="!entries.length" class="muted">Belum ada observasi atau temuan untuk aset ini.</p>
            <ul v-else class="map-tree" aria-label="Relasi aset">
              <li v-for="branch in branches" :key="branch.key">
                <button v-if="!branch.root" class="map-node" :aria-pressed="selection?.key === 'branch:' + branch.key"
                  @click="select('branch:' + branch.key, branch.label, branch.observations)">
                  <small>{{ asset.kind === 'ip' ? 'Domain terkait' : 'IP terkait' }}</small>
                  <strong>{{ branch.label }}</strong>
                </button>
                <ul v-if="branch.observations.some(entry => entry.origin || childDomain(entry))" class="map-tree" :class="{ 'root-services': branch.root }">
                  <template v-for="entry in branch.observations" :key="entryKey(entry)">
                    <li v-if="entry.origin || childDomain(entry)">
                      <button class="map-node map-service" :aria-pressed="selection?.key === entryKey(entry)"
                        @click="select(entryKey(entry), entry.origin || entry.assetValue, [entry])">
                        <small>{{ entry.origin ? 'Layanan HTTP' : 'Subdomain terkait' }}</small><strong>{{ entry.origin || entry.assetValue }}</strong>
                      </button>
                    </li>
                  </template>
                </ul>
              </li>
              <li v-for="host in entries.filter((e): e is Subdomain => e.kind === 'subdomain')" :key="entryKey(host)">
                <button class="map-node" :aria-pressed="selection?.key === entryKey(host)" @click="select(entryKey(host),host.hostname,[host])">
                  <small>Subdomain · {{ host.source }}</small><strong>{{ host.hostname }}</strong>
                </button>
              </li>
              <li v-for="finding in findings" :key="finding.id">
                <button class="map-node map-finding" :aria-pressed="selection?.key === finding.id"
                  @click="select(finding.id, finding.title, [finding])">
                  <small>Temuan · {{ finding.severity }}</small><strong>{{ finding.title }}</strong>
                </button>
              </li>
            </ul>
          </div>
          <div v-else class="map-list">
            <p v-if="!entries.length" class="muted">Belum ada observasi atau temuan untuk aset ini.</p>
            <ul v-else aria-label="Daftar aset dan temuan">
              <li v-for="entry in entries" :key="entryKey(entry)">
                <button class="map-node" :aria-pressed="selection?.key === entryKey(entry)"
                  @click="select(entryKey(entry), entryLabel(entry), [entry])">
                  <strong>{{ entryLabel(entry) }}</strong>
                  <small v-if="entry.kind === 'observation'">{{ entry.assetValue }} → {{ entry.ip }}</small>
                  <small v-else-if="entry.kind === 'subdomain'">Subdomain · {{ entry.source }}</small>
                  <small v-else>Temuan · {{ entry.severity }}</small>
                </button>
              </li>
            </ul>
          </div>
          <div v-if="offset || mapMore" class="actions map-pagination">
            <button class="button secondary" :disabled="!offset" @click="offset -= 50">Sebelumnya</button>
            <button class="button secondary" :disabled="!mapMore" @click="offset += 50">Berikutnya</button>
          </div>
        </div>
        <section class="map-panel map-inspector" aria-labelledby="map-detail-title" aria-live="polite">
          <h3 id="map-detail-title">Detail aset</h3>
          <p class="map-detail-name">{{ selection?.label || asset.value }}</p>
          <dl v-if="!selection" class="map-properties">
            <div><dt>Jenis</dt><dd>{{ asset.kind }}</dd></div>
            <div><dt>Environment</dt><dd>{{ asset.environment }}</dd></div>
            <div><dt>Port Scope</dt><dd>{{ asset.ports || 'Tidak dibatasi' }}</dd></div>
            <div><dt>Path Scope</dt><dd>{{ asset.path || '/' }}</dd></div>
          </dl>
          <ul v-else class="record-list">
            <li v-for="entry in selection.entries" :key="entryKey(entry)">
              <template v-if="entry.kind === 'observation'">
                <strong>{{ entry.origin ? 'Respons HTTP teramati' : 'Relasi dari impor DNS' }}</strong>
                <span>{{ entry.assetValue }} → {{ entry.ip }}</span>
                <span class="muted">{{ entry.origin ? 'Terakhir terlihat' : 'Terakhir diimpor' }} · {{ scanTime(entry.observedAt) }}</span>
                <span v-if="entry.scanStatus === 'completed'">
                  {{ entry.scanHasFindings ? 'Scan aset selesai dengan temuan' : 'Scan aset selesai tanpa temuan' }}
                </span>
                <span v-else-if="entry.scanStatus">{{ scanStatus[entry.scanStatus] }}</span>
                <button v-if="entry.scanId" class="button secondary" @click="emit('openScan', entry.scanId)">Buka scan</button>
              </template>
              <template v-else>
                <span v-if="entry.kind === 'subdomain'">{{ entry.source }} · {{ scanTime(entry.observedAt) }}</span>
                <span v-else>{{ entry.severity }} · {{ statusLabels[entry.status] ?? entry.status }}</span>
                <button v-if="entry.kind === 'finding'" class="button secondary" @click="emit('openFinding', entry.id)">Buka temuan</button>
              </template>
            </li>
          </ul>
        </section>
      </div>

      <div class="map-tools">
      <details v-if="asset.kind === 'domain' || asset.kind === 'subdomain'" class="map-panel">
        <summary>Pohon subdomain</summary>
        <div class="map-tool-body">
          <button class="button secondary" :disabled="syncBusy" @click="fetchSubdomains">{{ syncBusy ? 'Mengambil subdomain…' : 'Ambil subdomain dari crt.sh' }}</button>
        <p v-if="syncNote" role="status">{{ syncNote }}</p>
        <p v-if="syncError" role="alert" class="error">{{ syncError }}</p>
        <strong>{{ asset.value }}</strong>
        <SubdomainChildren :key="asset.id + '/' + revision" :path="base + '/' + asset.id + '/subdomains'" :parent="asset.value" />
        </div>
      </details>
      <details v-if="asset.kind === 'domain' || asset.kind === 'subdomain'" class="map-panel map-import">
        <summary>Impor relasi DNS</summary>
        <form class="form-stack" @submit.prevent="importIPs">
          <label>Alamat IP untuk {{ asset.value }}
            <textarea v-model="ipInput" rows="3" maxlength="4000" required :disabled="saving" aria-describedby="dns-format" />
          </label>
          <p id="dns-format" class="hint">Tempel hingga 100 alamat IPv4 atau IPv6 dari catatan DNS, dipisahkan baris baru atau koma.</p>
          <p v-if="importError" class="error" role="alert">{{ importError }}</p>
          <p v-if="importStatus" role="status">{{ importStatus }}</p>
          <div><button class="button secondary" :disabled="saving">Simpan relasi</button></div>
        </form>
      </details>
      </div>
    </template>
  </section>
</template>

<style scoped>
.map-workspace {
  --panel: #171719;
  --canvas: #080809;
  --border: #343438;
  --muted: #adadb5;
  --accent: #f2f2f4;
  --line: #77777f;
  padding: clamp(12px, 3vw, 26px);
  color: #eeeef0;
  background: #101012;
  color-scheme: dark;
  border: 1px solid #343438;
  border-radius: 14px;
  overflow-wrap: anywhere;
}
.map-heading, .map-controls, .map-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
}
.map-heading h2 { margin: 0; font-size: 1.5rem; }
.map-controls { margin: 1rem 0; align-items: end; }
.map-controls label { flex: 1 1 16rem; min-width: 0; }
.map-workspace :is(select, textarea, .secondary) {
  background: var(--canvas);
  color: inherit;
  border-color: var(--border);
}
.map-workspace .primary {
  background: var(--accent);
  color: #121214;
  border-color: var(--accent);
}
.map-workspace :is(button, select, textarea, summary):focus-visible {
  outline-color: #dadade;
}
.map-layout { display: grid; grid-template-columns: minmax(0, 7fr) minmax(13rem, 3fr); gap: .75rem; }
.map-panel { min-width: 0; background: var(--panel); border: 1px solid var(--border); border-radius: 10px; }
.map-toolbar, .map-inspector, .map-pagination { padding: 1rem; }
.map-toolbar h3, .map-inspector h3 { margin: 0; }
.map-views { display: flex; gap: 3px; padding: 3px; border: 1px solid var(--border); border-radius: 8px; }
.map-views .button { background: transparent; border-color: transparent; padding: .45rem .65rem; }
.map-views [aria-pressed="true"] { background: #303036; color: #f4f4f5; }
.map-metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin: 0; border-block: 1px solid var(--border); }
.map-metrics > div { padding: .65rem 1rem; }
.map-metrics > div + div { border-inline-start: 1px solid var(--border); }
.map-metrics dt, .map-properties dt { color: var(--muted); font-size: .78rem; }
.map-metrics dd { margin: .25rem 0 0; font-size: 1.15rem; font-weight: 650; font-variant-numeric: tabular-nums; }
.map-canvas {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  align-items: start;
  align-content: start;
  min-height: 18rem;
  padding: 1.25rem;
  background: radial-gradient(circle, #333338 1px, transparent 1px) 0 0 / 18px 18px, var(--canvas);
  border-radius: 0 0 10px 10px;
}
.map-canvas > p { margin: .5rem 0 .5rem 1rem; }
.map-node {
  --node-accent: #8fcce5;
  position: relative;
  display: grid;
  gap: .25rem;
  width: 100%;
  padding: .55rem .65rem;
  text-align: left;
  color: inherit;
  background: #202023;
  border: 1px solid var(--border);
  border-radius: 7px;
  font: inherit;
  font-size: .88rem;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.map-node small { color: var(--node-accent); font-size: .73rem; }
.map-node:hover, .map-node[aria-pressed="true"] { border-color: var(--node-accent); }
.map-node[aria-pressed="true"] { background: #303035; }
.map-root, .map-service { --node-accent: var(--accent); }
.map-root { margin-top: 0; }
.map-finding { --node-accent: #f5bd90; }
.map-tree, .map-list ul { list-style: none; margin: 0; padding: 0; }
.map-tree { --connector: 1rem; }
.map-tree > li { position: relative; padding: .55rem 0 0 var(--connector); }
.map-tree > li::before {
  content: '';
  position: absolute;
  inset-inline-start: 0;
  top: 0;
  bottom: 0;
  border-inline-start: 1px solid var(--line);
}
.map-tree > li::after {
  content: '';
  position: absolute;
  inset-inline-start: 0;
  top: calc(.55rem + 1rem);
  width: var(--connector);
  border-top: 1px solid var(--line);
}
.map-tree > li:last-child::before { bottom: auto; height: calc(.55rem + 1rem); }
.map-canvas > .map-tree > li:first-child::before { top: calc(.55rem + 1rem); }
.map-canvas > .map-tree > li:only-child::before { height: 0; }
.map-tree .map-tree { margin-inline-start: .85rem; }
.map-tree > li:has(> .root-services) { padding: 0; }
.map-tree > li:has(> .root-services)::after { display: none; }
.map-tree .root-services { margin-inline-start: 0; }
.map-list { background: var(--canvas); }
.map-list p { margin: 0; padding: 1rem; }
.map-list li + li { border-top: 1px solid var(--border); }
.map-list .map-node { border: 1px solid transparent; border-radius: 0; background: transparent; padding: .65rem 1rem; }
.map-list .map-node:is(:hover, [aria-pressed="true"]) { border-color: var(--node-accent); background: #252528; }
.map-pagination { border-top: 1px solid var(--border); }
.map-detail-name { margin: .65rem 0; color: var(--accent); font-weight: 650; }
.map-properties { margin: 0; }
.map-properties > div { padding: .6rem 0; border-top: 1px solid var(--border); }
.map-properties dd { margin: .2rem 0 0; font-size: .9rem; }
.map-inspector .record-list { font-size: .85rem; }
.map-import { margin-top: .75rem; }
.map-import summary { padding: .9rem 1rem; font-weight: 650; cursor: pointer; }
.map-import form { padding: 0 1rem 1rem; }
@media (max-width: 820px) {
  .map-layout { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 520px) {
  .map-canvas { grid-template-columns: minmax(0, 1fr); padding: .85rem; }
  .map-canvas > .map-tree { margin: 0 0 0 1rem; }
  .map-canvas > .map-tree > li:first-child::before { top: 0; }
  .map-canvas > .map-tree > li:only-child::before { height: calc(.55rem + 1rem); }
  .map-metrics > div { padding-inline: .5rem; }
}
.map-workspace { padding: 0; border: 0; background: transparent; }
.map-page-title { margin: 0; font-size: clamp(1.5rem, 3vw, 2rem); }
.map-page-heading { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: .75rem; }
.map-page-heading p { margin: .3rem 0 0; }
.map-controls { padding: .85rem 1rem; border: 1px solid var(--border); border-radius: 12px; background: #121215; }
.map-controls .button, .map-page-heading .button { padding: .65rem .85rem; }
.map-layout { grid-template-columns: minmax(0, 2.4fr) minmax(15rem, 1fr); gap: 1rem; }
.map-panel { background: #111114; border-radius: 12px; }
.map-toolbar { padding: 1rem; }
.map-toolbar .hint { margin-top: .25rem; }
.map-metrics { border-top: 0; background: #0d0d10; }
.map-metrics > div { display: flex; flex-direction: column-reverse; justify-content: flex-end; gap: .15rem; }
.map-metrics dd { margin: 0; font-size: 1.3rem; }
.map-canvas {
  max-height: 35rem;
  overflow: auto;
  scrollbar-width: thin;
  background: radial-gradient(circle, #373740 1px, transparent 1px) 0 0 / 20px 20px, var(--canvas);
}
.map-node { border-radius: 9px; background: #16161b; }
.map-node:hover { background: #1e1e25; }
.map-node[aria-pressed="true"] { background: #24242c; box-shadow: inset 2px 0 var(--node-accent); }
.map-root { --node-accent: #d8caff; background: #201c2a; }
.map-service { --node-accent: #a2d8be; }
.map-list { max-height: 35rem; overflow: auto; scrollbar-width: thin; }
.map-inspector { position: sticky; top: 1rem; max-height: 37rem; overflow: auto; scrollbar-width: thin; }
.map-detail-name { padding: .7rem .8rem; background: #1c1c24; border-radius: 7px; }
.map-inspector .record-list li { gap: .45rem; }
.map-tools { display: grid; gap: .65rem; margin-top: 1rem; }
.map-tools details { margin: 0; }
.map-tools summary { padding: .85rem 1rem; cursor: pointer; font-weight: 650; }
.map-tools details[open] > summary { border-bottom: 1px solid var(--border); }
.map-tool-body { padding: .85rem 1rem 1rem; }
.map-tool-body > strong { display: block; margin-top: .75rem; }
.map-import form { padding-top: .85rem; }
@media (max-width: 1050px) {
  .map-layout { grid-template-columns: minmax(0, 1fr); }
  .map-inspector { position: static; }
}

</style>
