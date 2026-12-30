<script setup lang="ts">
import { nextTick, onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Asset, type Page } from './api'
import AssetTriageSettings from './AssetTriageSettings.vue'

const { projectId, editable, draft } = defineProps<{ projectId: string; editable: boolean; draft?: {value: string; environment: string} }>()
const emit = defineEmits<{ openInventory: [value: string, environment: string] }>()
const api = useAPI()
const endpoint = `/projects/${projectId}/assets`
const assets = shallowRef<Asset[]>([])
const hasMore = shallowRef(false)
const loading = shallowRef(false)
const saving = shallowRef(false)
const error = shallowRef('')
const saveError = shallowRef('')
const saved = shallowRef('')
const adding = shallowRef(Boolean(draft))
const triageAsset = shallowRef('')
const address = shallowRef<HTMLInputElement>()
const addButton = shallowRef<HTMLButtonElement>()
const kinds: Record<string, string> = { domain: 'Domain', subdomain: 'Subdomain', ip: 'IP', api: 'URL API' }
const placeholders: Record<string, string> = { domain: 'example.test', subdomain: 'api.example.test', ip: '192.0.2.15', api: 'https://api.example.test/v1' }
const form = reactive({ kind: draft ? 'subdomain' : 'domain', value: draft?.value ?? '', environment: draft?.environment ?? 'staging', ports: draft ? '443' : '', path: '' })

async function load(append = false) {
 loading.value = true
 error.value = ''
 try {
  const page = await api.json<Page<Asset>>(endpoint + '?offset=' + (append ? assets.value.length : 0))
  assets.value = append ? [...assets.value, ...page.items] : page.items
  hasMore.value = page.hasMore
 } catch (e) {
  error.value = errorMessage(e)
 } finally {
  loading.value = false
 }
}

async function toggleForm() {
 if (saving.value) return
 adding.value = !adding.value
 saveError.value = ''
 await nextTick()
 if (adding.value) address.value?.focus()
 else addButton.value?.focus()
}

async function save() {
 if (saving.value || loading.value) return
 saving.value = true
 saveError.value = ''
 saved.value = ''
 try {
  await api.json(endpoint, body(form))
  if (draft && form.kind === 'subdomain') {
   emit('openInventory', form.value.trim(), form.environment.trim())
   return
  }
  saved.value = 'Aset ' + form.value + ' ditambahkan ke scope.'
  form.value = ''
  await load()

 } catch (e) {
  saveError.value = errorMessage(e)
 } finally {
  saving.value = false
  if (saved.value) {
   await nextTick()
   address.value?.focus()
  }
 }
}
async function removeAsset(asset: Asset) {
 if (loading.value || saving.value || !editable) return
 if (!window.confirm(`Hapus ${asset.value} (${asset.environment}) dari scope? Observasi layanan dan pengaturan terkait aset ini juga dapat terhapus.`)) return
 saving.value = true
 saved.value = ''
 error.value = ''
 try {
  await api.json(endpoint + '/' + asset.id, { method: 'DELETE' })
  assets.value = assets.value.filter(item => item.id !== asset.id)
  saved.value = 'Aset ' + asset.value + ' dihapus dari scope.'
  await load()
 } catch (e) {
  error.value = errorMessage(e)
 } finally {
  saving.value = false
 }
}
onMounted(() => load())
</script>

<template>
 <section class="scope" aria-labelledby="scope-heading">
  <header class="scope-heading">
   <div>
    <h2 id="scope-heading">Scope aset</h2>
    <p class="muted">Aset yang diizinkan untuk pengujian proyek ini.</p>
   </div>
   <button v-if="editable" ref="addButton" type="button" class="button primary" aria-controls="scope-form"
    :aria-expanded="adding" :aria-busy="saving" :disabled="saving" @click="toggleForm">{{ adding ? 'Tutup formulir' : '+ Tambah aset' }}</button>
  </header>

  <p v-if="saved" class="success" role="status">{{ saved }}</p>
  <form v-if="editable" v-show="adding" id="scope-form" class="surface form-stack" @submit.prevent="save">
   <h3>Tambahkan aset ke scope</h3>
   <div class="scope-fields">
    <label>Jenis aset<select v-model="form.kind" :disabled="saving"><option v-for="(label,kind) in kinds" :key="kind" :value="kind">{{ label }}</option></select></label>
    <label class="address-field">Alamat aset<input ref="address" v-model="form.value" :disabled="saving" required maxlength="2000" :placeholder="placeholders[form.kind]" /></label>
    <label>Environment<input v-model="form.environment" :disabled="saving" required maxlength="80" /></label>
    <label>Port yang diizinkan<input v-model="form.ports" :disabled="saving" maxlength="200" placeholder="443,8443" /></label>
    <label>Batas path<input v-model="form.path" :disabled="saving" maxlength="1000" placeholder="/api" /></label>
   </div>
   <p class="hint">URL API menggunakan HTTP atau HTTPS tanpa kredensial, query, atau fragment. Menambah aset tidak memulai pemindaian.</p>
   <p v-if="saveError" class="error" role="alert">{{ saveError }}</p>
   <button type="submit" class="button primary" :aria-busy="saving" :disabled="saving || loading">{{ saving ? 'Menyimpan…' : 'Simpan aset' }}</button>
  </form>

  <p v-if="error" class="error" role="alert">{{ error }} <button type="button" class="back-link retry" :disabled="loading || saving" @click="load()">Muat ulang</button></p>
  <p v-if="loading" class="muted" role="status">Memuat scope…</p>
  <div v-else-if="!error && !assets.length" class="surface empty">
   <h3>Belum ada aset dalam scope</h3>
   <p v-if="editable" class="muted">Daftarkan aset sebelum mencatat temuan.</p>
  </div>
  <ul v-if="assets.length" class="scope-list">
   <li v-for="asset in assets" :key="asset.id">
    <div class="asset-name">
     <div class="asset-tags"><span class="badge">{{ kinds[asset.kind] || asset.kind }}</span><span>{{ asset.environment }}</span></div>
     <strong>{{ asset.value }}</strong>
    </div>
    <dl class="asset-limits">
     <div><dt>Port</dt><dd>{{ asset.ports || 'Tidak dibatasi' }}</dd></div>
     <div><dt>Path</dt><dd><code>{{ asset.path || '/' }}</code></dd></div>
    </dl>
    <div v-if="editable" class="asset-triage">
     <button type="button" class="button secondary" :aria-expanded="triageAsset === asset.id"
      @click="triageAsset = triageAsset === asset.id ? '' : asset.id">{{ triageAsset === asset.id ? 'Tutup pengaturan triase' : 'Atur triase & penanggung jawab' }}</button>
     <AssetTriageSettings v-if="triageAsset === asset.id" :key="asset.id" :project-id="projectId" :asset-id="asset.id" />
     <button type="button" class="button secondary" :disabled="saving || loading" :aria-label="'Hapus ' + asset.value + ' dari scope'" @click="removeAsset(asset)">Hapus dari scope</button>
    </div>
   </li>
  </ul>
  <button v-if="hasMore" class="button secondary" :aria-busy="loading" :disabled="loading || saving" @click="load(true)">Muat aset lainnya</button>
 </section>
</template>

<style scoped>
.scope-heading,.asset-tags{display:flex;flex-wrap:wrap;align-items:center;gap:.7rem}
.scope-heading{justify-content:space-between;margin-bottom:1.25rem}
.scope-heading h2{margin:0;font-size:clamp(1.5rem,3vw,2rem)}
.scope-heading p{margin:.35rem 0 0}
.form-stack h3{margin:0}
.scope-fields{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:.85rem}
.address-field{grid-column:span 2}
.scope-list{list-style:none;margin:0 0 1rem;padding:0;border:1px solid var(--border);border-radius:12px;background:var(--panel)}
.scope-list li{display:grid;grid-template-columns:minmax(0,1fr) minmax(12rem,35%);align-items:center;gap:1rem;padding:1rem;overflow-wrap:anywhere}
.scope-list li+li{border-top:1px solid var(--border)}
.asset-triage{grid-column:1/-1;display:grid;justify-items:start;gap:.75rem}.asset-triage>div{width:100%}
.asset-tags{font-size:.78rem;color:var(--muted);margin-bottom:.4rem}
.asset-name strong{font-family:ui-monospace,monospace;font-size:.9rem}
.asset-limits{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:.75rem;margin:0}
.asset-limits dt{color:var(--muted);font-size:.76rem}
.asset-limits dd{font-size:.85rem;margin:.25rem 0 0}
.retry{margin:0 .3rem;text-decoration:underline}
@media(max-width:700px){
 .scope-list li{grid-template-columns:1fr}
 .scope-fields{grid-template-columns:repeat(2,minmax(0,1fr))}
 .address-field{grid-column:1/-1;grid-row:1}
}
</style>
