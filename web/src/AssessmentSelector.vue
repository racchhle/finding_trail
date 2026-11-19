<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { body, errorMessage, useAPI, type Page } from './api'
import { scanTime } from './scanTypes'

type Assessment = { id: string; name: string; createdAt: string }
const { projectId, disabled } = defineProps<{ projectId: string; disabled: boolean }>()
const selected = defineModel<string>({ required: true })
const api = useAPI(), path = `/projects/${projectId}/assessments`
const items = shallowRef<Assessment[]>([])
const name = ref(''), busy = ref(false), more = ref(false), error = ref(''), message = ref('')
async function load(reset = false) {
  const offset = reset ? 0 : items.value.length
  const page = await api.json<Page<Assessment>>(`${path}?offset=${offset}`)
  items.value = reset ? page.items : [...items.value,...page.items]
  more.value = page.hasMore
}
async function refresh() {
  busy.value = true
  error.value = ''
  try { await load() } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
async function save() {
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    await api.json(path,body({ name: name.value }))
    message.value = 'Penilaian disimpan sebagai pilihan pembanding.'
    name.value = ''
    await load(true)
    if (!items.value.some(item => item.id === selected.value)) selected.value = ''
  } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
onMounted(refresh)
</script>
<template>
  <section class="form-stack"><h3>Perbandingan antarpenilaian</h3>
    <label>Pembanding untuk PDF<select v-model="selected" :disabled="disabled || busy">
      <option value="">Tanpa pembanding</option>
      <option v-for="item in items" :key="item.id" :value="item.id">{{ item.name }} · {{ scanTime(item.createdAt) }}</option>
    </select></label>
    <button v-if="more || error" class="button secondary" :disabled="disabled || busy" @click="refresh">Muat daftar pembanding</button>
    <details><summary>Simpan kondisi proyek saat ini</summary>
      <form class="form-stack" @submit.prevent="save">
        <p class="hint">Simpan Scope, status dan severity temuan, serta jumlah retest lulus dan gagal sebagai acuan untuk ekspor berikutnya.</p>
        <label>Nama penilaian<input v-model="name" maxlength="100" required :disabled="disabled || busy"></label>
        <button class="button secondary" :disabled="disabled || busy || !name.trim()">Simpan penilaian</button>
      </form>
    </details>
    <p v-if="message" role="status">{{ message }}</p><p v-if="error" class="error" role="alert">{{ error }}</p>
  </section>
</template>
