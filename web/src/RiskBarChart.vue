<script setup lang="ts">
import { computed } from 'vue'

type Metric = 'findings' | 'subdomains' | 'ports' | 'technologies'
type Row = { environment: string } & Record<Metric, number>
const props = defineProps<{ rows: Row[]; labels: Record<Metric,string> }>()
const emit = defineEmits<{ inspect: [environment: string, metric: Metric] }>()
const series = [
 {key:'findings', color:'#ffad80'},
 {key:'subdomains', color:'#b8a6ff'},
 {key:'ports', color:'#88c8ef'},
 {key:'technologies', color:'#8dd9ba'}
] as const
const ordered = computed(() => [...props.rows].sort((a,b) => a.environment.localeCompare(b.environment,'id')))
const maximum = computed(() => props.rows.reduce((max,row) => Math.max(max,...series.map(s => row[s.key])),0))
const format = new Intl.NumberFormat('id-ID')
function barHeight(value: number) {
 return (maximum.value ? value / maximum.value * 100 : 0) + '%'
}
</script>

<template>
 <div class="comparison" aria-label="Diagram batang per environment" role="region">
  <ul class="legend" aria-label="Legenda metrik">
   <li v-for="item in series" :key="item.key">
    <span :style="{ background: item.color }" aria-hidden="true"></span>{{ labels[item.key] }}
   </li>
  </ul>
  <div class="plot">
   <div class="axis" aria-hidden="true">
    <span>{{ format.format(maximum || 1) }}</span><span>0</span>
   </div>
   <div class="scroll" tabindex="0" aria-label="Grafik yang dapat digulir">
    <div class="groups">
     <section v-for="row in ordered" :key="row.environment" class="group">
      <div class="columns">
       <button v-for="(item,index) in series" :key="item.key" type="button" aria-haspopup="dialog" :title="labels[item.key]+' · '+format.format(row[item.key])"
        :aria-label="labels[item.key]+' di '+row.environment+': '+format.format(row[item.key])+'. Buka rincian'"
        :style="{ '--metric-color': item.color, '--delay': index * 55 + 'ms', '--height': barHeight(row[item.key]) }"
        @click="emit('inspect',row.environment,item.key)">
        <span class="bar" aria-hidden="true"></span>
        <strong class="value">{{ format.format(row[item.key]) }}</strong>
       </button>
      </div>
      <h3 :title="row.environment">{{ row.environment }}</h3>
     </section>
    </div>
   </div>
  </div>
 </div>

</template>

<style scoped>
.comparison { min-width: 0; margin-bottom: 1rem; }
.legend { display: flex; flex-wrap: wrap; gap: .45rem .8rem; margin: 0 0 .75rem; padding: 0; list-style: none; }
.legend li { display: flex; align-items: center; gap: .35rem; color: var(--muted); font-size: .74rem; }
.legend span { width: .6rem; height: .6rem; border-radius: 2px; }
.plot { --plot-height: 8rem; display: flex; gap: .45rem; padding: .9rem .65rem .65rem; border: 1px solid var(--border); border-radius: 12px; background: #0b0b0e; }
.axis { display: flex; flex-direction: column; justify-content: space-between; margin-top: 1.25rem; height: var(--plot-height); color: var(--muted); font-size: .68rem; text-align: right; }
.scroll { min-width: 0; flex: 1; overflow-x: auto; scrollbar-width: thin; }
.groups { display: flex; width: max-content; min-width: 100%; padding-bottom: .35rem; }
.group { flex: 1 0 7rem; min-width: 0; }
.columns {
 position: relative;
 display: flex;
 justify-content: center;
 gap: .2rem;
 padding: 1.25rem .35rem 0;
 border-bottom: 1px solid #55555e;
 background: repeating-linear-gradient(to top, #303037 0 1px, transparent 1px calc(var(--plot-height) / 4));
 background-clip: content-box;
}
.group button { position: relative; width: clamp(1.25rem, 16%, 2rem); height: var(--plot-height); padding: 0; border: 0; border-radius: 4px; color: #eeeef0; background: transparent; cursor: pointer; }
.group button:is(:hover,:focus-visible) { background: #ffffff0b; z-index: 1; }
.group button:focus-visible { outline-offset: -2px; }
.bar {
 position: absolute;
 inset: auto 12% 0;
 height: var(--height);
 min-height: 2px;
 border-radius: 4px 4px 0 0;
 transform-origin: bottom;
 background: linear-gradient(to top, color-mix(in srgb, var(--metric-color), #09090b 30%), var(--metric-color));
}
.value { position: absolute; left: 50%; bottom: calc(var(--height) + 3px); transform: translateX(-50%); font-size: .65rem; max-width: 100%; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }
.group h3 { margin: .5rem .2rem 0; text-align: center; font-size: .78rem; overflow-wrap: anywhere; }
@media (prefers-reduced-motion: no-preference) {
 .bar { animation: rise .45s ease-out var(--delay) both; transition: height .25s ease-out; }
 .value { animation: appear .2s ease-out calc(var(--delay) + .24s) both; }
 @keyframes rise { from { transform: scaleY(0); } }
 @keyframes appear { from { opacity: 0; } }
}
</style>
