<script setup lang="ts">
import { ref } from 'vue'
import { body, errorMessage, useAPI } from './api'
import { readHttpxLine, httpxThumbnail } from './httpxImport'
const props = defineProps<{projectId:string}>()
const emit = defineEmits<{saved:[]}>()
const api = useAPI()
const environment = ref(''), file = ref<File>(), busy = ref(false), message = ref(''), errors = ref<string[]>([])
async function save() {
  if (!file.value || busy.value) return
  busy.value = true
  message.value = ''
  errors.value = []
  let saved = 0, skipped = 0, failed = 0
  try {
    if (file.value.size > 16*1024*1024) throw new Error('Batas ukuran file 16 MiB.')
    const lines = (await file.value.text()).split(/\r?\n/)
    for (const [index,line] of lines.entries()) {
      if (!line.trim()) continue
      try {
        const item = readHttpxLine(line,environment.value.trim())
        if (!item) { skipped++; continue }
        const thumbnail = item.screenshot ? await httpxThumbnail(item.screenshot) : undefined
        await api.json(`/projects/${props.projectId}/inventory/services`,body({...item.record, source: 'httpx', thumbnail}))
        saved++
      } catch(e) {
        failed++
        if (errors.value.length < 10) errors.value.push(`Baris ${index+1}: ${e instanceof SyntaxError ? 'JSON tidak valid' : errorMessage(e)}`)
      }
    }
    message.value = `${saved} observasi disimpan · ${skipped} hasil tanpa respons dilewati · ${failed} baris gagal.`
  } catch(e) { errors.value.push(errorMessage(e)) }
  finally { busy.value = false; if (saved) emit('saved') }
}
</script>
<template>
  <details class="surface"><summary>Impor laporan httpx</summary>
    <form class="form-stack" @submit.prevent="save">
      <label>Environment<input v-model.trim="environment" required maxlength="80" :disabled="busy" placeholder="staging"></label>
      <label>Laporan httpx (.jsonl)<input type="file" accept=".jsonl,.ndjson,.json" required :disabled="busy" @change="file = ($event.target as HTMLInputElement).files?.[0]; message = ''; errors = []"></label>
      <p class="hint">Satu hasil per baris. Observasi terbaru untuk host, environment, dan port yang sama menggantikan detail sebelumnya.</p>
      <button class="button secondary" :disabled="busy || !file || !environment">{{ busy ? 'Mengimpor…' : 'Impor laporan' }}</button>
    </form>
    <p v-if="message" role="status">{{ message }}</p>
    <ul v-if="errors.length" role="alert"><li v-for="error in errors" :key="error">{{ error }}</li></ul>
  </details>
</template>
