<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { errorMessage, useAPI, type Page } from './api'
import { scanStatus, scanTime, type ScanJob } from './scanTypes'

const { projectId, assetId } = defineProps<{ projectId: string; assetId: string }>()
const emit = defineEmits<{ openScan: [id: string] }>()
const api = useAPI()
const jobs = shallowRef<ScanJob[]>([])
const loading = ref(true), more = ref(false), error = ref('')
async function load() {
  loading.value = true
  error.value = ''
  try {
    const page = await api.json<Page<ScanJob>>(`/projects/${projectId}/scans?assetId=${assetId}&limit=20&offset=${jobs.value.length}`)
    jobs.value = [...jobs.value, ...page.items]
    more.value = page.hasMore
  } catch (e) { error.value = errorMessage(e) }
  finally { loading.value = false }
}
onMounted(load)
</script>
<template>
  <section><h3>Riwayat scan aset</h3>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="loading" role="status">Memuat scan…</p>
    <p v-else-if="!jobs.length && !error" class="muted">Belum ada pekerjaan scan untuk aset ini.</p>
    <ul class="record-list"><li v-for="job in jobs" :key="job.id">
      <button class="back-link scan-link" @click="emit('openScan',job.id)">{{ scanTime(job.createdAt) }} · {{ scanStatus[job.status] }}</button>
      <small>{{ job.trigger === 'manual' ? 'Manual' : 'Terjadwal' }} · {{ job.profileId }}</small>
    </li></ul>
    <button v-if="more || error" class="button secondary" :disabled="loading" @click="load">{{ error ? 'Coba lagi' : 'Muat scan lainnya' }}</button>
  </section>
</template>
<style scoped>.scan-link { margin:0; text-align:left; width:fit-content; }</style>
