<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { errorMessage, useAPI, type Page } from './api'
import { inventoryPackage } from './inventoryPackage'
import { packageAdvisories, type InventoryPackage } from './packageAdvisories'

const props = defineProps<{ projectId:string }>()
const emit = defineEmits<{ openAsset:[asset:string, environment:string] }>()
type Evidence = { asset:string; environment:string; label:string; sources:string[] }
type Group = { pkg:InventoryPackage; evidence:Evidence[] }
type Result = Group & { ids:string[] }
const api = useAPI()
const results = shallowRef<Result[]>([])
const busy = ref(false), complete = ref(false), error = ref(''), query = ref('')
const skipped = ref(0), checked = ref(0), failed = ref(0)
type AssetMatch = { asset:string; environment:string; packages:{ key:string; label:string; sources:string[]; ids:string[] }[] }
const assets = computed(() => {
  const grouped = new Map<string,AssetMatch>()
  for (const result of results.value) {
    for (const row of result.evidence) {
      const key = JSON.stringify([row.asset,row.environment])
      const asset = grouped.get(key) ?? { asset:row.asset, environment:row.environment, packages:[] as AssetMatch['packages'] }
      asset.packages.push({ key:JSON.stringify([result.pkg.name,result.pkg.version,row.label]), label:row.label, sources:row.sources, ids:result.ids })
      grouped.set(key,asset)
    }
  }
  return [...grouped.values()].sort((a,b) => a.asset.localeCompare(b.asset) || a.environment.localeCompare(b.environment))
})
const visible = computed(() => {
  const term = query.value.trim().toUpperCase()
  return assets.value.map(asset => ({
    ...asset,
    packages:asset.packages.map(pkg => ({ ...pkg, ids:pkg.ids.filter(id => id.includes(term)) })).filter(pkg => pkg.ids.length)
  })).filter(asset => asset.packages.length)
})
const controller = new AbortController()
onMounted(check)
onUnmounted(() => controller.abort())

async function check() {
  if (busy.value) return
  busy.value = true
  complete.value = false
  checked.value = failed.value = skipped.value = 0
  results.value = []
  error.value = ''
  const groups = new Map<string,Group>()
  try {
    let offset = 0
    while (true) {
      const page = await api.json<Page<Evidence>>(`/projects/${props.projectId}/inventory/cve-components?limit=100&offset=${offset}`, { signal:controller.signal })
      for (const row of page.items) {
        const pkg = inventoryPackage(row.label)
        if (!pkg) { skipped.value++; continue }
        const key = pkg.name + '@' + pkg.version
        const group = groups.get(key) ?? { pkg, evidence:[] }
        group.evidence.push(row)
        groups.set(key,group)
      }
      if (!page.hasMore) break
      offset += page.items.length
    }
    for (const group of groups.values()) {
      controller.signal.throwIfAborted()
      try {
        const matches = await packageAdvisories(group.pkg, AbortSignal.any([controller.signal, AbortSignal.timeout(30000)]))
        if (matches.length) results.value = [...results.value,{ ...group, ids:matches.map(m => m.id).sort() }]
        checked.value++
      } catch (e) {
        controller.signal.throwIfAborted()
        failed.value++
      }
    }
    complete.value = true
  } catch (e) { if (!controller.signal.aborted) error.value = errorMessage(e) }
  finally { busy.value = false }
}
</script>
<template>
  <section class="impact" aria-labelledby="impact-title">
    <header>
      <h2 id="impact-title">Aset yang mungkin terdampak CVE</h2>
      <p>Cocokkan versi paket di inventaris dengan advisory OSV.</p>
    </header>
    <div class="overview">
      <div class="metric"><strong>{{ complete || results.length ? assets.length : '—' }}</strong><span>Aset kandidat</span></div>
      <div class="metric"><strong>{{ complete || busy ? checked : '—' }}</strong><span>Versi paket diperiksa</span></div>
    </div>
    <div class="controls">
      <button class="run" :disabled="busy" @click="check">{{ busy ? 'Mencocokkan…' : complete ? 'Cocokkan ulang' : 'Cocokkan inventaris' }} <span aria-hidden="true">↻</span></button>
      <small>OSV menerima nama paket, ekosistem, dan versi.</small>
    </div>
    <p v-if="error" class="notice" role="alert">{{ error }}</p>
    <p v-if="failed || skipped" class="notice" role="status"><span v-if="failed">{{ failed }} pemeriksaan OSV gagal. </span><span v-if="skipped">{{ skipped }} label di luar cakupan.</span></p>
    <p v-if="complete && !assets.length && checked" class="notice">Belum ada kecocokan pada versi paket yang berhasil diperiksa.</p>
    <p v-else-if="complete && !checked && !failed" class="notice">Belum ada paket dengan nama dan versi yang didukung. Contoh label: jQuery:2.1.3.</p>
    <div v-if="assets.length" class="results">
      <input type="search" v-model="query" aria-label="Cari ID CVE" placeholder="Cari ID CVE…" />
      <p v-if="!visible.length">Tidak ada kandidat untuk ID tersebut.</p>
      <div class="asset-list">
        <article v-for="asset in visible" :key="JSON.stringify([asset.asset,asset.environment])">
          <div class="asset-heading">
            <button class="asset-name" @click="emit('openAsset',asset.asset,asset.environment)">{{ asset.asset }} <span aria-hidden="true">↗</span></button>
            <span class="environment">{{ asset.environment }}</span>
          </div>
          <details v-for="pkg in asset.packages" :key="pkg.key" :open="query.trim() ? true : undefined">
            <summary><code>{{ pkg.label }}</code><span>{{ pkg.ids.length }} CVE</span></summary>
            <small>Sumber observasi · {{ pkg.sources.join(', ') }}</small>
            <div class="links"><a v-for="id in pkg.ids" :key="id" :href="'https://www.cve.org/CVERecord?id='+id" target="_blank" rel="noreferrer">{{ id }}</a></div>
          </details>
        </article>
      </div>
    </div>
  </section>
</template>
<style scoped>
.impact { color:#efeff2; background:#0b0b0d; border:1px solid #323237; border-radius:10px; overflow:hidden; min-width:0; }
header, .controls, .results { padding:1rem; }
header h2 { margin:0; font-size:1rem; line-height:1.35; }
header p, small, .notice { font-size:.8rem; line-height:1.5; color:#b7b7c0; }
header p { margin:.35rem 0 0; }
.overview { display:grid; grid-template-columns:1fr 1fr; margin:0 1rem; padding:.8rem 0; border-block:1px solid #313136; }
.metric { display:grid; gap:.15rem; }
.metric + .metric { padding-left:.9rem; border-left:1px solid #313136; }
.metric strong { font:600 1.55rem/1.1 ui-monospace,monospace; }
.metric:first-child strong { color:#ffc38d; }
.metric span { font-size:.75rem; color:#bdbdc5; }
.controls { display:grid; gap:.45rem; }
.run { display:flex; justify-content:space-between; align-items:center; background:#eaddcf; color:#211b16; border:0; border-radius:5px; padding:.58rem .75rem; font-size:.85rem; font-family:inherit; font-weight:600; cursor:pointer; }
.run:hover:enabled { background:#fff0df; }
.run:disabled { opacity:.7; }
.notice { margin:.1rem 1rem .85rem; }
.results { border-top:1px solid #313136; }
input { width:100%; box-sizing:border-box; background:#121215; color:inherit; border:1px solid #48484f; border-radius:5px; padding:.55rem .7rem; }
.asset-list { max-height:30rem; overflow-y:auto; }
article { padding:.95rem .15rem; }
article + article { border-top:1px solid #323238; }
.asset-heading,.links { display:flex; align-items:center; gap:.45rem; flex-wrap:wrap; }
.asset-name { border:none; background:none; color:inherit; font-family:ui-monospace,monospace; font-weight:650; padding:.2rem 0; cursor:pointer; text-align:left; overflow-wrap:anywhere; }
.asset-name:hover { text-decoration:underline; }
.environment { font-size:.7rem; border-radius:4px; padding:.15rem .35rem; background:#26262b; color:#d0d0d6; overflow-wrap:anywhere; }
details { border-left:2px solid #524437; margin:.5rem 0 0 .2rem; padding:.2rem 0 .2rem .65rem; }
summary { cursor:pointer; font-size:.8rem; overflow-wrap:anywhere; }
summary span { color:#ffc38d; margin-left:.5rem; white-space:nowrap; }
details small { display:block; margin:.4rem 0; }
.links a { color:#e2c1a1; font: .74rem/1.5 ui-monospace,monospace; }
:where(button,input,summary,a):focus-visible { outline:2px solid #ffa960; outline-offset:2px; }
</style>
