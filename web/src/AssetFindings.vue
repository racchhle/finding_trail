<script setup lang="ts">
import { onMounted, shallowRef } from 'vue'
import { useAPI, errorMessage, statusLabels, type Finding, type Page } from './api'

const { projectId, assetId } = defineProps<{ projectId: string; assetId: string }>()
const emit = defineEmits<{ openFinding: [id: string] }>()
const api = useAPI()
const items = shallowRef<Finding[]>([])
const more = shallowRef(false)
const loading = shallowRef(true)
const error = shallowRef('')
async function load() {
  loading.value = true
  error.value = ''
  try {
    const page = await api.json<Page<Finding>>(`/projects/${projectId}/findings?assetId=${assetId}&offset=${items.value.length}`)
    items.value = [...items.value, ...page.items]
    more.value = page.hasMore
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)
</script>

<template>
  <section>
    <h3>Temuan pada aset ini</h3>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="loading" role="status">Memuat temuan…</p>
    <p v-else-if="!error && !items.length" class="muted">Belum ada temuan tercatat untuk aset ini.</p>
    <ul v-if="items.length" class="record-list">
      <li v-for="item in items" :key="item.id">
        <button class="back-link" @click="emit('openFinding', item.id)">{{ item.title }}</button>
        <small>{{ item.severity }} · {{ statusLabels[item.status] ?? item.status }}</small>
      </li>
    </ul>
    <button v-if="more || error" class="button secondary" :disabled="loading" @click="load">
      {{ error ? 'Coba lagi' : 'Muat temuan lainnya' }}
    </button>
  </section>
</template>

<style scoped>
.back-link { margin: 0; text-align: left; width: fit-content; }
</style>
