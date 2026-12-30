<script setup lang="ts">
import { computed, ref } from 'vue'
import { scanTime } from './scanTypes'
import { findInterfaceCandidates, type HTTPObservation } from './interfaceExposure'

const props = defineProps<{ observations: HTTPObservation[]; hasMore: boolean; loading: boolean }>()
const emit = defineEmits<{ evidence: [id: string]; draft: [candidate: { title: string; url: string }] }>()
const category = ref('all')
const candidates = computed(() => findInterfaceCandidates(props.observations))
const visible = computed(() => candidates.value.filter(item => category.value === 'all' || item.category === category.value))
</script>

<template>
 <section class="surface exposure" aria-labelledby="interface-exposure-title">
  <div class="exposure-heading">
   <div><h3 id="interface-exposure-title">Paparan antarmuka</h3><p class="hint">Kandidat berdasarkan judul halaman yang sudah tercatat.</p></div>
   <label>Jenis antarmuka<select v-model="category">
    <option value="all">Semua jenis</option><option value="admin">Panel admin</option>
    <option value="debug">Halaman debug</option><option value="api">Dokumentasi API</option>
   </select></label>
  </div>
  <p v-if="loading" role="status" class="muted">Memuat observasi URL…</p>
  <p v-else-if="!visible.length" class="muted">Belum ada kandidat untuk pilihan ini.</p>
  <ul v-if="visible.length" class="exposure-list">
   <li v-for="item in visible" :key="item.category+' '+item.url">
    <div class="tags">
     <span class="badge" :data-category="item.category">{{ item.label }}</span>
     <span v-if="item.login" class="badge">Judul menunjukkan login</span>
     <span v-if="item.status" class="badge">HTTP {{ item.status }}</span>
    </div>
    <strong>{{ item.title }}</strong><code>{{ item.url }}</code>
    <p class="hint">{{ item.sources.join(' · ') || 'Sumber belum tercatat' }} · {{ scanTime(item.lastSeen) }}</p>
    <p class="hint">Keterjangkauan publik belum diketahui.</p>
    <div class="actions">
     <button v-if="item.evidenceId" type="button" class="button secondary" @click="emit('evidence',item.evidenceId)">Buka bukti URL</button>
     <button type="button" class="button secondary" @click="emit('draft',{ title: item.label+': '+item.title, url: item.url })">Buat draf temuan</button>
    </div>
   </li>
  </ul>
  <p v-if="hasMore" class="hint">Muat URL lainnya dari inventaris untuk memeriksa observasi berikutnya.</p>
 </section>
</template>

<style scoped>
.exposure{margin:1rem 0;padding:1rem;background:#111217;border-color:#363943}
.exposure-heading{display:flex;align-items:end;justify-content:space-between;gap:.7rem;flex-wrap:wrap}
.exposure-heading h3{margin:0 0 .3rem}
.exposure-heading select,.actions .button{padding:.45rem .65rem}
.exposure-list{list-style:none;margin:.65rem 0;padding:0;max-height:26rem;overflow:auto;scrollbar-width:thin}
.exposure-list li{display:grid;gap:.4rem;border-top:1px solid var(--border);padding:.85rem 0;overflow-wrap:anywhere}
.exposure-list code{color:#c8d6e9}.tags{display:flex;gap:.35rem;flex-wrap:wrap}
[data-category=admin]{background:#312642;color:#e3caff}
[data-category=debug]{background:#39291e;color:#ffd1a3}
[data-category=api]{background:#203348;color:#acd8ff}
</style>
