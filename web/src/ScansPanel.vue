<script setup lang="ts">
import { computed, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { useAPI, body, errorMessage, type Asset, type Page } from './api'
import { scanStatus, scanDays, scanTime, type ScanJob, type ScanDetail, type ScanSchedule } from './scanTypes'
import { scanIsActive, startScanPolling } from './scanPolling'
import ScanScheduleEditor from './ScanScheduleEditor.vue'
import ScanJobDetail from './ScanJobDetail.vue'
import AssetCveCheck from './AssetCveCheck.vue'
const { projectId, initialAsset, initialJobId = '' } = defineProps<{ projectId: string; initialAsset?: Asset; initialJobId?: string }>()
const emit = defineEmits<{ openFinding: [id: string]; openMap: [asset: Asset] }>()
const api = useAPI(), base = '/projects/' + projectId
const settings = shallowRef({ rate: 5, concurrency: 2, timeoutSeconds: 900 })
const assets = shallowRef<Asset[]>([]), assetMore = shallowRef(false)
const selected = shallowRef<string[]>(initialAsset ? [initialAsset.id] : [])
const profileId = shallowRef('http-baseline-v1'), parameters = shallowRef('id'), confirmed = shallowRef(false)
const jobs = shallowRef<ScanJob[]>([]), schedules = shallowRef<ScanSchedule[]>([])
const detail = shallowRef<ScanDetail | null>(null), selectedJob = shallowRef(initialJobId)
const offset = shallowRef(0), more = shallowRef(false), resultOffset = shallowRef(0)
const scheduleOffset = shallowRef(0), scheduleMore = shallowRef(false)
const error = shallowRef(''), busy = shallowRef(false), ready = shallowRef(false)
const editing = shallowRef(false), editSchedule = shallowRef<ScanSchedule | null>(null)
const availableAssets = computed(() => initialAsset && !assets.value.some(a => a.id === initialAsset.id) ? [initialAsset, ...assets.value] : assets.value)
const selectedAssets = computed(() => availableAssets.value.filter(a => selected.value.includes(a.id)))
const hasActive = computed(() => jobs.value.some(j => scanIsActive(j.status)) || !!detail.value && scanIsActive(detail.value.job.status))
const safeInjection = computed(() => profileId.value === 'web-safe-injection-v1')
const nucleiSQLi = computed(() => profileId.value === 'nuclei-sqli-v1')
const injectionProfile = computed(() => safeInjection.value || nucleiSQLi.value)
const selectedParameters = computed(() => parameters.value.split(',').map(value => value.trim()).filter(Boolean))
watch(profileId, () => { confirmed.value = false })
let disposed = false, loading = false, reloadRequested = false, stopPolling: (() => void) | undefined
async function load() {
 if (disposed) return
 if (loading) { reloadRequested = true; return }
 loading = true
 const requestedJob = selectedJob.value, requestedResultOffset = resultOffset.value, requestedOffset = offset.value
 try {
  const [jobPage, schedulePage, selectedDetail] = await Promise.all([
   api.json<Page<ScanJob>>(base + '/scans?limit=20&offset=' + offset.value),
   api.json<Page<ScanSchedule>>(base + '/scan-schedules?limit=20&offset=' + scheduleOffset.value),
   selectedJob.value ? api.json<ScanDetail>(base + '/scans/' + selectedJob.value + '?offset=' + resultOffset.value) : Promise.resolve(null),
  ])
  if (disposed) return
  if (requestedOffset === offset.value) { jobs.value = jobPage.items; more.value = jobPage.hasMore }
  schedules.value = schedulePage.items; scheduleMore.value = schedulePage.hasMore
  if (requestedJob === selectedJob.value && requestedResultOffset === resultOffset.value) detail.value = selectedDetail
  else reloadRequested = true
  error.value = ''
 } finally { loading = false; if (reloadRequested && !disposed) { reloadRequested = false; void refresh() } }
}
async function refresh() { try { await load() } catch (e) { if (!disposed) error.value = errorMessage(e) } }
async function loadAssets() {
 const page = await api.json<Page<Asset>>(base + '/assets?limit=100&offset=' + assets.value.length)
 if (!disposed) { assets.value = [...assets.value, ...page.items]; assetMore.value = page.hasMore }
}
async function start() {
 busy.value = true; error.value = ''
 try {
  const result = await api.json<{id: string}>(base + '/scans', body({ assetIds: selected.value, profileId: profileId.value, parameters: injectionProfile.value ? selectedParameters.value : [] }))
  selectedJob.value = result.id; resultOffset.value = 0; offset.value = 0
  await load()
 } catch (e) { error.value = errorMessage(e) } finally { busy.value = false }
}
async function cancel(id: string) {
 busy.value = true
 try { await api.json(base + '/scans/' + id + '/cancel', body({})); await load() }
 catch (e) { error.value = errorMessage(e) } finally { busy.value = false }
}
async function openJob(id: string) { selectedJob.value = id; detail.value = null; resultOffset.value = 0; await refresh() }
async function pageJobs(value: number) { offset.value = value; await refresh() }
async function pageResults(value: number) { resultOffset.value = value; await refresh() }
function edit(schedule: ScanSchedule | null) { editSchedule.value = schedule; editing.value = true }
async function saved() { editing.value = false; editSchedule.value = null; await refresh() }
onMounted(async () => {
 try {
  const [config] = await Promise.all([api.json<{rate: number; concurrency: number; timeoutSeconds: number}>(base + '/scan-settings'), loadAssets()])
  settings.value = config
  if (disposed) return
  ready.value = true
  stopPolling = startScanPolling(load, e => { error.value = errorMessage(e) }, () => hasActive.value ? 3000 : 15000)
 } catch (e) { error.value = errorMessage(e) }
})
onUnmounted(() => { disposed = true; stopPolling?.() })
</script>

<template>
 <section aria-labelledby="scan-title">
  <div class="section-heading"><div><p class="eyebrow">PEMERIKSAAN OTOMATIS</p><h2 id="scan-title">Scan kerentanan</h2><p class="muted">Jalankan pemeriksaan HTTP pada aset scope, atau atur pengulangan baseline harian dan mingguan.</p></div><button class="button secondary" :disabled="busy" @click="refresh">Perbarui</button></div>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="!ready" role="status">Memuat aset scan…</p>
  <form v-else class="surface" @submit.prevent="start" :aria-busy="busy">
   <h3>Mulai scan manual</h3>
   <label>Profil scan<select v-model="profileId" :disabled="busy"><option value="http-baseline-v1">HTTP baseline v1</option><option value="web-safe-injection-v1">XSS dan SQL injection aman v1</option><option value="nuclei-sqli-v1">Nuclei SQLi tags + DAST v1</option><option value="cors-misconfiguration-v1">CORS misconfiguration v1</option></select></label>
   <p v-if="profileId === 'http-baseline-v1'" class="hint">Paparan .git, .env, directory listing, dan header nosniff. Tidak mencakup seluruh jenis kerentanan.</p>
   <p v-else-if="profileId === 'cors-misconfiguration-v1'" class="hint">Dua GET tanpa autentikasi menguji origin arbitrer dan null. Wildcard dilaporkan sebagai info/low; pantulan origin dengan credential sebagai medium. Tanpa preflight, cookie, redirect, atau pengambilan data.</p>
   <template v-else>
    <p v-if="safeInjection" class="hint">Reflected XSS diverifikasi dengan marker DOM pada Chromium terisolasi; SQL injection memakai perbandingan boolean. Tanpa autentikasi, pengambilan data, atau enumerasi database. Semua IP target wajib masuk allowlist administrator.</p>
    <p v-else class="hint">Template publik SQLi high/critical dijalankan pada tahap tags, lalu DAST menguji parameter terpilih. Template diperbarui otomatis dan OAST eksternal aktif. Request dibatasi pada scope dengan metode GET/HEAD/POST/PUT; template time-based-sqli dikecualikan secara eksplisit.</p>
    <label>Parameter GET untuk DAST (maksimal 3, pisahkan dengan koma)<input v-model="parameters" :disabled="busy" placeholder="id, q" autocomplete="off" required /></label>
    <label class="asset-option"><input type="checkbox" v-model="confirmed" :disabled="busy" /><span>{{ nucleiSQLi ? 'Saya memastikan target adalah milik sendiri atau lingkungan uji berizin, serta mengizinkan auto-update template dan callback OAST eksternal.' : 'Saya memastikan target adalah milik sendiri atau lingkungan uji berizin dan parameter bukan untuk login maupun tindakan sensitif.' }}</span></label>
   </template>
   <fieldset :disabled="busy"><legend>Pilih aset scope (maksimal 10 target, termasuk port)</legend>
    <p v-if="!availableAssets.length" class="muted">Tambahkan aset pada tab Scope aset terlebih dahulu.</p>
    <label v-for="asset in availableAssets" :key="asset.id" class="asset-option"><input type="checkbox" :value="asset.id" v-model="selected" /><span>{{ asset.value }} <small class="muted">· {{ asset.environment }}{{ asset.ports ? ' · port ' + asset.ports : '' }}{{ asset.path ? ' · path ' + asset.path : '' }}</small></span></label>
   </fieldset>
   <button v-if="assetMore" class="button secondary" type="button" :disabled="busy" @click="loadAssets().catch(e => error = errorMessage(e))">Muat aset berikutnya</button>
   <p class="hint">Satu scan aktif untuk seluruh aplikasi · {{ injectionProfile ? Math.min(settings.rate, 2) : settings.rate }} request/detik · Maksimal {{ settings.timeoutSeconds / 60 }} menit · Target privat memerlukan allowlist administrator.</p>
   <p v-if="selected.length"><strong>{{ selected.length }} aset dipilih:</strong> {{ selectedAssets.map(a => a.value).join(', ') }}</p>
   <button class="button primary" :disabled="busy || !selected.length || selected.length > 10 || (injectionProfile && (!selectedParameters.length || !confirmed))">{{ busy ? 'Memproses…' : 'Mulai scan pada aset terpilih' }}</button>
  </form>
  <AssetCveCheck v-for="asset in selectedAssets" :key="projectId + asset.id" :asset="asset" />
  <div class="section-heading spaced"><div><h3>Jadwal berulang</h3><p class="hint">Semua jadwal menggunakan WIB (Asia/Jakarta).</p></div><button class="button secondary" :disabled="busy || editing" @click="edit(null)">Tambah jadwal</button></div>
  <p v-if="!schedules.length" class="muted">Belum ada jadwal. Scan hanya berjalan saat dimulai secara manual.</p>
  <ul class="schedule-list"><li v-for="schedule in schedules" :key="schedule.id"><div><strong>{{ schedule.frequency === 'daily' ? 'Setiap hari' : 'Setiap ' + scanDays[schedule.weekday] }} pukul {{ schedule.clock }} WIB</strong><p class="hint">{{ schedule.enabled ? 'Aktif · Berikutnya: ' + scanTime(schedule.nextRunAt) : 'Nonaktif' }} · {{ schedule.targets.length }} target</p><p v-if="schedule.reason" class="error">{{ schedule.reason }}</p></div><button class="button secondary" :disabled="busy" @click="edit(schedule)">Ubah</button></li></ul>
  <ScanScheduleEditor v-if="editing" :key="editSchedule?.id + ':' + editSchedule?.version" :project-id="projectId" :assets="assets" :schedule="editSchedule" @saved="saved" @cancel="editing = false" />
  <div v-if="scheduleOffset || scheduleMore" class="actions"><button class="button secondary" :disabled="!scheduleOffset" @click="scheduleOffset -= 20; refresh()">Jadwal sebelumnya</button><button class="button secondary" :disabled="!scheduleMore" @click="scheduleOffset += 20; refresh()">Jadwal berikutnya</button></div>
  <div class="section-heading spaced"><h3>Riwayat scan</h3><span class="hint" role="status">{{ hasActive ? 'Pembaruan setiap 3 detik' : 'Pembaruan setiap 15 detik' }}</span></div>
  <p v-if="!jobs.length" class="muted">Belum ada pekerjaan scan.</p>
  <ul class="job-list"><li v-for="job in jobs" :key="job.id"><button class="job-link" :aria-current="selectedJob === job.id ? 'true' : undefined" @click="openJob(job.id)"><span><strong>{{ scanStatus[job.status] || job.status }}</strong><small>{{ scanTime(job.createdAt) }} · {{ job.trigger === 'manual' ? 'Manual' : 'Terjadwal' }} · {{ job.targets.length }} target</small></span><span>{{ job.resultCount }} hasil</span></button></li></ul>
  <div v-if="offset || more" class="actions"><button class="button secondary" :disabled="!offset" @click="pageJobs(Math.max(0, offset - 20))">Scan sebelumnya</button><button class="button secondary" :disabled="!more" @click="pageJobs(offset + 20)">Scan berikutnya</button></div>
  <ScanJobDetail v-if="detail" :detail="detail" :offset="resultOffset" :busy="busy" @cancel="cancel" @page="pageResults"
   @open-finding="emit('openFinding', $event)" @open-map="emit('openMap', $event)" />
 </section>
</template>

<style scoped>
.asset-option{display:flex;gap:8px;align-items:flex-start;margin:8px 0;overflow-wrap:anywhere}.asset-option input{width:auto;margin-top:4px;flex-shrink:0}fieldset{border:1px solid var(--border);border-radius:8px;padding:12px 16px;max-height:280px;overflow:auto;margin:20px 0}legend{font-weight:600}.spaced{margin-top:32px}.schedule-list,.job-list{list-style:none;padding:0}.schedule-list>li{display:flex;justify-content:space-between;align-items:center;gap:16px;padding:16px 0;border-bottom:1px solid var(--border)}.job-list>li{border-bottom:1px solid var(--border)}.job-link{display:flex;align-items:center;justify-content:space-between;text-align:left;gap:16px;width:100%;padding:16px;border:0;border-radius:8px;background:var(--panel);color:inherit;cursor:pointer;font:inherit}.job-link[aria-current=true]{background:#202023;box-shadow:inset 3px 0 var(--action)}.job-link small{display:block;margin-top:4px;color:var(--muted)}.actions{display:flex;gap:12px;flex-wrap:wrap}@media(max-width:600px){.job-link,.schedule-list>li{align-items:flex-start;flex-direction:column}}
</style>
