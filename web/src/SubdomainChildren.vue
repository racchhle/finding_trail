<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { errorMessage, useAPI, type Page } from './api'

type Branch = { hostname: string; hasChildren: boolean; sources: string[] }
const props = defineProps<{ path: string; parent: string }>()
const api = useAPI()
const rows = ref<Branch[]>([]), open = ref<string[]>([])
const busy = ref(false), more = ref(false), error = ref('')
async function load() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const params = new URLSearchParams({parent: props.parent, offset: String(rows.value.length)})
    const page = await api.json<Page<Branch>>(`${props.path}?${params}`)
    rows.value.push(...page.items)
    more.value = page.hasMore
  } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
function toggle(host: string) {
  open.value = open.value.includes(host) ? open.value.filter(item => item !== host) : [...open.value,host]
}
onMounted(load)
</script>
<template>
  <ul v-if="rows.length" class="domain-tree">
    <li v-for="row in rows" :key="row.hostname">
      <button v-if="row.hasChildren" class="branch" :aria-expanded="open.includes(row.hostname)" @click="toggle(row.hostname)">
        <span aria-hidden="true">{{ open.includes(row.hostname) ? '▾' : '▸' }}</span> {{ row.hostname }}
      </button>
      <strong v-else>{{ row.hostname }}</strong>
      <small>{{ row.sources.length ? row.sources.join(' · ') : 'Cabang dari nama subdomain' }}</small>
      <SubdomainChildren v-if="open.includes(row.hostname)" :path="path" :parent="row.hostname" />
    </li>
  </ul>
  <p v-if="busy" role="status">Memuat cabang…</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <p v-else-if="!rows.length" class="muted">Belum ada subdomain tercatat di bawah {{ parent }}.</p>
  <button v-if="more || error" class="button secondary" :disabled="busy" @click="load">{{ error ? 'Coba lagi' : 'Muat cabang lainnya' }}</button>
</template>
<style scoped>
.domain-tree{list-style:none;padding-left:1rem;border-left:1px solid var(--border);margin:.6rem 0}
li{padding:.4rem 0;overflow-wrap:anywhere}.branch,strong{font:600 .88rem ui-monospace,monospace;color:inherit}.branch{padding:.25rem 0;background:none;border:none;text-align:left;cursor:pointer}.branch:hover{text-decoration:underline}small{display:block;color:var(--muted)}
</style>
