<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { getCveFeed, type Feed } from './cveFeed'
import AdvisoryGlobe from './AdvisoryGlobe.vue'
const feed = shallowRef<Feed>()
const error = ref(''), busy = ref(false), query = ref(''), expanded = ref(false), paused = ref(false)
const number = new Intl.NumberFormat('id-ID')
const date = new Intl.DateTimeFormat('id-ID',{dateStyle:'long',timeZone:'Asia/Jakarta'})
const matches = computed(() => {
 const term = query.value.trim().toLowerCase()
 return feed.value?.items.filter(item => [item.id,item.summary,item.severity].some(value => value.toLowerCase().includes(term))) || []
})
watch(query, () => { expanded.value = false })
async function load(refresh = false) {
 if (busy.value) return
 busy.value = true
 error.value = ''
 try { feed.value = await getCveFeed(refresh) }
 catch (e) { error.value = e instanceof Error && e.message.startsWith('NVD') ? e.message : 'Advisory belum dapat dimuat dari NVD. Coba lagi nanti.' }
 finally { busy.value = false }
}
function instant(value:string) {return new Date(/Z$|[+-]\d\d:\d\d$/i.test(value)?value:value+'Z')}
function age(value:string) {
 const hours = Math.max(0,Math.floor(((feed.value?.asOf ?? Date.now())-instant(value).getTime())/3600000))
 return hours<1?'Baru':hours<24?hours+' jam lalu':Math.floor(hours/24)+' hari lalu'
}
onMounted(() => load())
</script>
<template>
 <section class="advisory" aria-labelledby="cve-title">
  <header><h2 id="cve-title">Advisory CVE terbaru</h2>
   <abbr title="Publikasi CVE global dari National Vulnerability Database">ⓘ</abbr>
   <button :disabled="busy" class="icon" aria-label="Perbarui feed NVD" title="Perbarui feed NVD" @click="load(true)">↻</button>
  </header>
  <div class="overview">
   <div class="metrics"><div><strong>{{ feed ? number.format(feed.week) : '—' }}</strong><small>Dalam 7 hari terakhir</small></div><div><strong>{{ feed ? number.format(feed.month) : '—' }}</strong><small>Dalam 30 hari terakhir</small></div></div>
   <p class="globe-key"><span aria-hidden="true"></span>Titik cahaya ilustratif</p>
   <AdvisoryGlobe :paused="paused" />
   <button class="motion" :aria-pressed="paused" :aria-label="paused?'Putar animasi globe':'Jeda animasi globe'" :title="paused?'Putar animasi globe':'Jeda animasi globe'" @click="paused=!paused">{{ paused?'▷':'Ⅱ' }}</button>
  </div>
  <p v-if="busy" role="status">Memuat advisory…</p><p v-if="error" role="alert">{{ error }}</p>
  <template v-if="feed">
   <div class="search"><i aria-hidden="true"></i><input type="search" v-model="query" placeholder="Cari kerentanan…" :aria-label="'Cari di '+feed.items.length+' advisory terbaru'"></div>
   <ul><li v-for="item in (expanded ? matches : matches.slice(0,12))" :key="item.id">
    <a :href="'https://nvd.nist.gov/vuln/detail/'+encodeURIComponent(item.id)" target="_blank" rel="noopener noreferrer">
     <div class="meta"><span class="severity" :data-level="item.severity">{{ item.severity }}</span><span class="cve">{{ item.id }}</span><time :datetime="instant(item.published).toISOString()" :title="date.format(instant(item.published))">{{ age(item.published) }}</time></div>
     <div class="description" :title="item.summary">{{ item.summary }}</div>
    </a></li></ul>
   <p v-if="!matches.length" role="status">Tidak ada advisory yang cocok.</p>
   <footer><button v-if="matches.length>12" @click="expanded=!expanded">{{ expanded?'Tampilkan lebih sedikit':'Lihat semua ('+matches.length+')' }}</button><small :title="new Date(feed.asOf).toLocaleString('id-ID')">Sumber: NVD</small></footer>
  </template>
 </section>
</template>
<style scoped>
.advisory{align-self:start;min-width:0;background:#09090b;color:#ebebef;border:1px solid #303036;border-radius:9px;overflow:hidden;font:400 13px/1.5 Inter,system-ui,sans-serif}
header,.meta,footer{display:flex;align-items:center;gap:6px}header{padding:14px 16px 8px}header h2{font-size:14px;line-height:1.4;letter-spacing:normal;margin:0}abbr,time,small{color:#a2a2ac}abbr{cursor:help;text-decoration:none}.icon,.motion,footer button{border:1px solid #36363d;background:transparent;color:#c4c4ce;border-radius:5px;cursor:pointer}.icon{margin-left:auto;font-size:17px;width:29px}.overview{position:relative;padding:4px 16px 0;overflow:hidden;border-bottom:1px solid #313137}.metrics{display:flex;gap:30px;position:relative;z-index:1}.metrics strong,.metrics small{display:block}.metrics strong{font-size:24px;letter-spacing:-.045em;font-variant-numeric:tabular-nums}.metrics small{font-size:12px}.overview canvas{margin:3px auto 0;max-width:320px}.motion{position:absolute;bottom:10px;right:12px;background:#101013}.search{position:relative;margin:12px 16px 6px}.search input{box-sizing:border-box;width:100%;height:36px;padding:0 9px 0 33px;background:#09090b;color:#e5e5e8;border:1px solid #46464e;border-radius:5px;font:inherit}.search i{position:absolute;left:12px;top:11px;width:10px;height:10px;border:1.5px solid #aaaab4;border-radius:50%}.search i:after{content:'';position:absolute;left:7px;top:8px;width:6px;height:1px;background:#aaaab4;transform:rotate(48deg)}ul{list-style:none;padding:0;margin:0;max-height:33rem;overflow-y:auto;scrollbar-width:thin;scrollbar-color:#404046 transparent}li{border-bottom:1px solid #202024}li a{color:inherit;display:block;text-decoration:none;padding:11px 16px}li a:hover,li a:focus-visible{background:#161619}.meta{flex-wrap:wrap}.severity,.cve{font-size:10px;line-height:17px;border-radius:20px;padding:1px 7px}.severity{background:#26262c;color:#c0c0cb;text-transform:uppercase}.severity[data-level=HIGH]{background:#492710;color:#ffb679}.severity[data-level=CRITICAL]{background:#45191e;color:#ff8e99}.severity[data-level=MEDIUM]{background:#3b3013;color:#f1cc76}.severity[data-level=LOW]{background:#172e40;color:#95c9ed}.cve{border:1px solid #333339;color:#bdbdc7}.meta time{margin-left:auto;font-size:11px}.description{margin-top:6px;color:#bbbbc5;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden;overflow-wrap:anywhere}footer{padding:12px 16px;justify-content:space-between}footer button{padding:5px 10px}.advisory>p{padding:0 16px}
.globe-key{display:flex;align-items:center;gap:.4rem;color:var(--muted);font-size:.72rem;margin:.6rem 0 0}
.globe-key span{width:.4rem;height:.4rem;border-radius:50%;background:#ffc48a;box-shadow:0 0 .45rem #ff8348}
</style>
