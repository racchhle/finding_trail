<script setup lang="ts">
import RiskBarChart from './RiskBarChart.vue'
import { ref, watch, onMounted } from 'vue'
import { useAPI, errorMessage, statusLabels, type Page } from './api'
const { projectId } = defineProps<{projectId:string}>()
const emit = defineEmits<{openFinding:[id:string];openAsset:[value:string,environment:string]}>()
const labels = {subdomains:'Subdomain', ports:'Port / protokol', technologies:'Teknologi', findings:'Temuan terbuka'}
type Metric = keyof typeof labels
type Totals = Record<Metric,number> & {environment:string}
type Detail = {id?:string;value:string;asset:string;sources:string[];severity?:string;confidence?:string;score?:number;priority?:number;status?:string}
const api=useAPI(), base=`/projects/${projectId}/risk`
const summary=ref<Totals[]>([]), more=ref(false), loading=ref(false), error=ref('')
const selected=ref<{environment:string;metric:Metric}>(), offset=ref(0), revision=ref(0)
const detail=ref<Page<Detail>>(), detailError=ref('')
async function load(append=false){
 if(loading.value)return
 loading.value=true;error.value=''
 try {
  const page=await api.json<Page<Totals>>(base+'/environments?offset='+(append?summary.value.length:0))
  summary.value=append?[...summary.value,...page.items]:page.items;more.value=page.hasMore
  if(!append){offset.value=0;revision.value++}
 } catch(e){error.value=errorMessage(e)} finally {loading.value=false}
}
const pageSize = 12
const drawer = ref<HTMLDialogElement>()
function inspect(environment:string,metric:Metric) {
 offset.value = 0
 selected.value = {environment,metric}
 drawer.value?.showModal()
}
function dismissBackdrop(event: MouseEvent) {
 const panel = drawer.value
 if (!panel || event.target !== panel) return
 const rect = panel.getBoundingClientRect()
 if (event.clientX < rect.left || event.clientX > rect.right) panel.close()
}
watch([selected,offset,revision],async ([choice,start],_,cleanup)=>{
 let active=true;cleanup(()=>{active=false});detail.value=undefined;detailError.value=''
 if(!choice)return
 try {
  const params=new URLSearchParams({...choice,offset:String(start),limit:String(pageSize)})
  const page=await api.json<Page<Detail>>(base+'/details?'+params)
  if(active)detail.value=page
 } catch(e){if(active)detailError.value=errorMessage(e)}
})
onMounted(()=>load())
</script>
<template>
 <section class="surface">
 <div class="section-heading"><h2>Risiko per environment</h2><button class="button secondary" :disabled="loading" @click="load()">Perbarui</button></div>
 <p v-if="error" role="alert">{{error}}</p>
 <p v-else-if="loading" role="status">Memuat ringkasan risiko…</p>
 <p v-else-if="!summary.length">Belum ada aset atau observasi.</p>
 <RiskBarChart v-if="summary.length" :rows="summary" :labels="labels" @inspect="inspect" />
 <button v-if="more" class="button secondary" :disabled="loading" @click="load(true)">Muat environment lainnya</button>
 <dialog ref="drawer" class="risk-drawer" aria-labelledby="risk-detail-title" @close="selected=undefined" @click="dismissBackdrop">
  <div v-if="selected" class="drawer-layout">
   <header class="drawer-head">
    <div><span class="environment-label">{{ selected.environment }}</span><h3 id="risk-detail-title">{{ labels[selected.metric] }}</h3></div>
    <button type="button" class="close-detail" aria-label="Tutup rincian" autofocus @click="drawer?.close()">×</button>
   </header>
   <div :key="selected.environment + selected.metric + offset" class="drawer-body">
    <details class="triage-note"><summary>{{ selected.metric==='findings' ? 'Cara menghitung prioritas' : 'Tentang rincian' }}</summary>
     <p v-if="selected.metric==='findings'">Prioritas P1–P5 memakai severity pentester (0–40), keyakinan sumber (+0–3), produksi (+1), bukti yang ditinjau (+2), aset kritis (+5), dan paparan publik (+5). Temuan informasional masuk P5.</p>
     <p v-else>Ringkasan menghitung nilai unik. Rincian menampilkan aset dan sumber untuk setiap nilai.</p>
     <p v-if="selected.metric==='findings'">Tenggat sejak konfirmasi adalah 24 jam untuk P1, 72 jam untuk P2, 7 hari untuk P3, 30 hari untuk P4, dan 90 hari untuk P5.</p>
    </details>
    <p v-if="detailError" role="alert">{{ detailError }} <button class="back-link" @click="revision++">Coba lagi</button></p>
    <p v-else-if="!detail" role="status">Memuat rincian…</p>
    <p v-else-if="!detail.items.length">Belum ada data.</p>
    <ul v-else class="detail-rows">
     <li v-for="row in detail.items" :key="JSON.stringify([row.id,row.value,row.asset])">
      <div class="detail-title"><strong>{{ row.value }}</strong><span v-if="row.severity" class="badge" :data-level="row.severity">{{ row.severity }}</span></div>
      <div class="row-actions"><button class="asset-link" @click="emit('openAsset',row.asset,selected.environment)">{{ row.asset }}</button>
       <button v-if="row.id" class="small-button" @click="emit('openFinding',row.id)">Buka temuan</button></div>
      <details v-if="row.sources.length || row.score!==undefined" class="row-info"><summary>{{ row.score!==undefined ? 'P'+row.priority+' · Skor '+row.score+' · Informasi triase' : 'Sumber data ('+row.sources.length+')' }}</summary>
       <p v-if="row.score!==undefined">{{ statusLabels[row.status!] || row.status }} · Confidence {{ row.confidence || 'tidak tersedia' }}</p>
       <p v-if="row.sources.length">{{ row.sources.join(' · ') }}</p>
      </details>
     </li>
    </ul>
   </div>
   <footer class="drawer-foot"><span aria-live="polite">{{ detail?.items.length ? (offset+1)+'–'+(offset+detail.items.length) : 'Halaman '+(offset/pageSize+1) }}</span>
    <button class="small-button" :disabled="!offset" @click="offset-=pageSize">Sebelumnya</button>
    <button class="small-button" :disabled="!detail?.hasMore" @click="offset+=pageSize">Berikutnya</button></footer>
  </div>
 </dialog>
 </section>
</template>
<style scoped>
.risk-drawer{position:fixed;inset:0 0 0 auto;margin:0;width:min(34rem,100%);max-width:100%;height:100dvh;max-height:100dvh;padding:0;border:0;border-left:1px solid var(--border);background:#101012;color:inherit;overflow:hidden;box-shadow:-1rem 0 4rem #0007}
.risk-drawer::backdrop{background:#0009}
.drawer-layout{display:grid;grid-template-rows:auto minmax(0,1fr) auto;height:100%}
.drawer-head,.drawer-foot,.detail-title,.row-actions{display:flex;align-items:center;justify-content:space-between;gap:.75rem}
.drawer-head,.drawer-foot{padding:1rem 1.25rem;background:#141416}
.drawer-head{border-bottom:1px solid var(--border)}.drawer-head h3{margin:.25rem 0 0;font-size:1.35rem}.environment-label{color:var(--muted);font-size:.85rem;overflow-wrap:anywhere}
.close-detail,.small-button{color:inherit;background:#202023;border:1px solid var(--border);border-radius:6px;cursor:pointer}
.close-detail{font-size:1.4rem;width:2.25rem;height:2.25rem;flex:none}
.small-button{padding:.4rem .65rem;font:inherit;font-size:.82rem}.small-button:disabled{cursor:default;opacity:.45}
.drawer-body{min-height:0;overflow:auto;overscroll-behavior:contain;padding:1rem 1.25rem;scrollbar-width:thin}
.drawer-foot{border-top:1px solid var(--border);padding-bottom:max(1rem,env(safe-area-inset-bottom))}.drawer-foot span{margin-right:auto;font-variant-numeric:tabular-nums;color:var(--muted)}
.detail-rows{margin:.6rem 0 0;padding:0;list-style:none}.detail-rows li{padding:.8rem 0;border-top:1px solid var(--border);overflow-wrap:anywhere}.detail-title{align-items:flex-start}.detail-title strong{font-size:.94rem}.detail-title .badge{flex:none}
.detail-title [data-level=critical],.detail-title [data-level=high]{color:#ffb995;background:#3b2521}.detail-title [data-level=medium]{color:#f2d184;background:#322b1a}
.row-actions{margin-top:.35rem;flex-wrap:wrap}.asset-link{border:0;background:none;color:var(--muted);text-decoration:underline;text-underline-offset:3px;padding:.2rem 0;overflow-wrap:anywhere;text-align:left;cursor:pointer}
.row-info,.triage-note{font-size:.8rem;color:var(--muted)}.row-info{margin-top:.35rem}summary{cursor:pointer}.drawer-body details p{margin:.4rem 0}
@media(prefers-reduced-motion:no-preference){.risk-drawer[open]{animation:drawer-in .18s ease-out}@keyframes drawer-in{from{transform:translateX(1rem);opacity:.4}}}
</style>
