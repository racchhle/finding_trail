<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { errorMessage, useAPI, type Page } from './api'
import { scanTime } from './scanTypes'

type State = Record<string, string | number | boolean>
type Event = { id: string; origin: string; source: string; at: string; previous: State; current: State }
const props = defineProps<{ projectId: string; assetId: string }>()
const api = useAPI()
const items = ref<Event[]>([]), busy = ref(false), error = ref(''), more = ref(false)
const labels: Record<string,string> = { ip:'Alamat IP', status:'Status HTTP', title:'Judul halaman', issuer:'Penerbit sertifikat', expiresAt:'Kedaluwarsa sertifikat', certificateName:'Nama sertifikat', tlsVersion:'Versi TLS', cipherSuite:'Cipher', chainVerified:'Rantai sertifikat terverifikasi' }
function display(key: string, value: State[string] | undefined) {
  if (value === undefined) return 'Belum tercatat'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Belum terkonfirmasi'
  return key === 'expiresAt' ? scanTime(String(value)) : String(value)
}
async function load() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const page = await api.json<Page<Event>>(`/projects/${props.projectId}/assets/${props.assetId}/exposure-history?limit=20&offset=${items.value.length}`)
    const seen = new Set(items.value.map(item => item.id))
    items.value.push(...page.items.filter(item => !seen.has(item.id)))
    more.value = page.hasMore
  } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
onMounted(load)
</script>
<template>
  <section class="surface">
    <h3>Perubahan paparan</h3>
    <p class="muted">Observasi HTTP dan TLS dibandingkan per layanan dan sumber. Entri pertama menjadi titik awal. Jeda pemeriksaan berarti kondisi layanan pada periode tersebut belum diketahui.</p>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <p v-if="busy" role="status">Memuat riwayat…</p>
    <p v-if="!busy && !error && !items.length">Belum ada observasi HTTP untuk aset ini.</p>
    <ol class="timeline">
      <li v-for="item in items" :key="item.id">
        <strong>{{ Object.keys(item.previous).length ? 'Perubahan teramati' : 'Observasi awal' }}</strong>
        <small>{{ scanTime(item.at) }} · {{ item.source }}</small>
        <code>{{ item.origin }} · {{ item.current.ip }}</code>
        <dl><template v-for="(value,key) in item.current" :key="key">
          <div v-if="value !== item.previous[key]"><dt>{{ labels[key] || key }}</dt>
            <dd><template v-if="Object.keys(item.previous).length">{{ display(key,item.previous[key]) }} → </template>{{ display(key,value) }}</dd>
          </div>
        </template></dl>
      </li>
    </ol>
    <button v-if="more || error" class="button secondary" :disabled="busy" @click="load">{{ error ? 'Coba lagi' : 'Muat lebih lama' }}</button>
  </section>
</template>
<style scoped>
.timeline { list-style:none; padding:0; }
li { margin-block:1rem; padding:.3rem 1rem; border-left:2px solid var(--action); }
small, code { display:block; overflow-wrap:anywhere; margin-top:.3rem; }
small, dt { color:var(--muted); }
dl { display:flex; flex-wrap:wrap; gap:.6rem 1.5rem; }
dt { font-size:.78rem; }
dd { margin:0; overflow-wrap:anywhere; }
</style>
