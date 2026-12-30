<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useAPI, errorMessage, statusLabels, type Asset, type Finding, type Page } from './api'

const props = defineProps<{projectId: string; severity: string}>()
const emit = defineEmits<{openFinding: [id: string]; clear: []}>()
type Trace = Pick<Finding, 'id' | 'title' | 'severity' | 'status' | 'source' | 'assetId'> & {asset: string}
const demo: Trace[] = [
 {id:'sample-1', assetId:'api', asset:'api.example.test', source:'Nuclei', title:'Konfigurasi TLS perlu ditinjau', severity:'high', status:'confirmed'},
 {id:'sample-2', assetId:'web', asset:'web.example.test', source:'Manual', title:'Header keamanan belum lengkap', severity:'low', status:'in_progress'},
 {id:'sample-3', assetId:'api', asset:'api.example.test', source:'Manual', title:'Informasi versi terekspos', severity:'info', status:'closed'}
]
const api = useAPI()
const traces = ref<Trace[]>([]), busy = ref(false), error = ref(''), sample = ref(false)
const page = ref(0), selected = ref(''), paused = ref(false)
const hover = ref('')
const highlight = computed(() => hover.value || selected.value)
const size = 4
let active = true
onUnmounted(() => { active = false })
async function readPages<T>(resource: string) {
 const items: T[] = []
 while (active) {
  const result = await api.json<Page<T>>('/projects/'+props.projectId+'/'+resource+'?limit=100&offset='+items.length)
  items.push(...result.items)
  if (!result.hasMore || !result.items.length) break
 }
 return items
}
async function refresh() {
 if (busy.value) return
 busy.value = true
 error.value = ''
 try {
  const [findings, assets] = await Promise.all([readPages<Finding>('findings'), readPages<Asset>('assets')])
  const names = new Map(assets.map(a => [a.id, a.value]))
  traces.value = findings.filter(f => f.status !== 'false_positive').map(f => ({...f, asset:names.get(f.assetId) || f.endpoint || 'Aset tanpa nama'}))
 } catch (e) { error.value = errorMessage(e) }
 finally { busy.value = false }
}
onMounted(refresh)
defineExpose({refresh})
watch(() => props.severity, () => { sample.value = false; page.value = 0; selected.value = '' })
watch(sample, () => { page.value = 0; selected.value = '' })
const filtered = computed(() => sample.value ? demo : traces.value.filter(f => !props.severity || f.severity === props.severity))
const segment = computed(() => filtered.value.slice(page.value * size, (page.value+1)*size))
const assets = computed(() => [...new Map(segment.value.map(f => [f.assetId,f.asset])).entries()])
const sources = computed(() => [...new Set(segment.value.map(f => f.source || 'Manual'))])
const statuses = computed(() => [...new Set(segment.value.map(f => f.status))])
const details = computed(() => filtered.value.filter(f => f.assetId === selected.value))
const lanes = computed(() => Math.max(sources.value.length, assets.value.length, statuses.value.length, 1))
const y = (index:number, count:number) => (index + 0.5) * lanes.value * 64 / count
const edges = computed(() => segment.value.map(f => {
 const mid = y(assets.value.findIndex(([id]) => id === f.assetId), assets.value.length)
 const start = y(sources.value.indexOf(f.source || 'Manual'), sources.value.length)
 const end = y(statuses.value.indexOf(f.status), statuses.value.length)
 return {id:f.id,asset:f.assetId,path:`M 18 ${start} C 31 ${start} 31 ${mid} 46 ${mid} H 54 C 69 ${mid} 69 ${end} 82 ${end}`}
}))
function move(delta:number) { page.value += delta; selected.value = '' }
watch(filtered, rows => { page.value = Math.min(page.value,Math.max(0,Math.ceil(rows.length/size)-1)); selected.value='' })
</script>

<template>
 <section class="exposure">
  <div class="section-heading"><div><p class="eyebrow">EXPOSURE MAP</p><h3>Peta paparan</h3></div>
   <label class="mode"><input type="checkbox" v-model="sample"> Data contoh</label></div>
  <div v-if="severity && !sample" class="filter">Severity · {{ severity }} <button class="back-link" @click="emit('clear')">Hapus filter</button></div>
  <p v-if="!sample && error" role="alert">{{ error }} <button class="back-link" @click="refresh">Coba lagi</button></p>
  <p v-else-if="!sample && busy" role="status">Memuat relasi temuan…</p>
  <p v-else-if="!filtered.length" class="empty-map">Belum ada temuan{{ severity ? ' untuk severity ini' : ' yang dapat dipetakan' }}.</p>
  <template v-else>
   <div class="scroll"><div class="canvas">
    <div class="legend"><span>Sumber temuan</span><span>Aset utama</span><span>Status penanganan</span></div>
    <div class="flow" :style="{height:lanes*64+'px'}" :class="{paused}">
     <svg aria-hidden="true" :viewBox="'0 0 100 '+lanes*64" preserveAspectRatio="none">
      <g v-for="edge in edges" :key="edge.id" :class="{dim:highlight && highlight!==edge.asset}">
       <path :d="edge.path" /><path class="pulse" pathLength="100" :d="edge.path" />
      </g>
     </svg>
     <div class="column"><span v-for="s in sources" :key="s" class="node">{{ s }}</span></div>
     <div class="column"><button v-for="[id,label] in assets" :key="id" class="node asset" :title="label" @mouseenter="hover=id" @mouseleave="hover=''" @focus="hover=id" @blur="hover=''" :aria-pressed="selected===id" @click="selected=selected===id?'':id">{{ label }}</button></div>
     <div class="column"><span v-for="s in statuses" :key="s" class="node">{{ statusLabels[s] || s }}</span></div>
    </div></div></div>
   <footer><span>{{ sample ? 'Simulasi' : 'Project' }} · {{ page*size+1 }}–{{ page*size+segment.length }} dari {{ filtered.length }} temuan</span>
    <button class="back-link" @click="paused=!paused">{{ paused ? 'Lanjutkan animasi' : 'Jeda animasi' }}</button>
    <template v-if="filtered.length>size"><button :disabled="!page" @click="move(-1)">Sebelumnya</button><button :disabled="(page+1)*size>=filtered.length" @click="move(1)">Berikutnya</button></template></footer>
   <div v-if="details.length || (severity && !sample)" class="records"><h4>{{ details.length ? details[0].asset : 'Temuan · '+severity }}</h4>
    <div v-for="f in (details.length ? details : segment)" :key="f.id"><span class="badge">{{ f.severity }}</span> <span v-if="sample">{{ f.title }}</span><button v-else class="back-link" @click="emit('openFinding',f.id)">{{ f.title }}</button></div></div>
  </template>
 </section>
</template>

<style scoped>
.exposure{margin:1.5rem 0;border:1px solid var(--border);border-radius:14px;overflow:hidden;background:#0b0b0d}.exposure .section-heading{padding:1.2rem;margin:0}.exposure h3,.eyebrow{margin:0}.eyebrow{margin-bottom:.35rem}.mode,footer,.legend,.filter{font-size:.85rem;color:var(--muted)}.mode{display:flex;align-items:center;gap:.4rem}.scroll{overflow-x:auto}.canvas{min-width:530px;background:radial-gradient(#343439 1px,transparent 1px);background-size:16px 16px;padding:1rem 0}.legend,.flow{display:flex;justify-content:space-between}.legend span,.column{width:32%;text-align:center}.flow{position:relative}.flow svg{position:absolute;inset:0;width:100%;height:100%;pointer-events:none}.flow path{fill:none;stroke:#787883;stroke-width:2;vector-effect:non-scaling-stroke}.flow path.pulse{stroke:#f5f5fa;stroke-width:3;stroke-dasharray:2 98;animation:travel 4s linear infinite}.paused .pulse{animation-play-state:paused!important}.dim{opacity:.12}.column{position:relative;display:flex;flex-direction:column;align-items:center;justify-content:space-around}.node{background:#202023;border:1px solid #515159;border-radius:7px;padding:.45rem .6rem;max-width:94%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:.84rem;color:#e8e8ea}.asset{background:#29292d;border-color:#74747d;cursor:pointer}.asset:hover,.asset:focus-visible,.asset[aria-pressed=true]{outline:2px solid var(--action)}.empty-map,.filter,.exposure>p,.records{padding:0 1.2rem 1rem}footer{display:flex;align-items:center;gap:1rem;flex-wrap:wrap;padding:.7rem 1.2rem;border-top:1px solid var(--border)}footer span{margin-right:auto}.records>div{padding:.4rem 0}.records h4{overflow-wrap:anywhere}@keyframes travel{to{stroke-dashoffset:-100}}@media(prefers-reduced-motion:reduce){.flow path.pulse{display:none}}
</style>