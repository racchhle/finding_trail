<script setup lang="ts">
import { ref } from 'vue'
import { body, errorMessage, useAPI } from './api'
const props = defineProps<{ projectId: string }>()
const emit = defineEmits<{ saved: [] }>()
const api = useAPI()
const environment = ref(''), source = ref('Naabu'), file = ref<File>()
const busy = ref(false), message = ref(''), error = ref('')
async function save() {
  if (!file.value || busy.value) return
  busy.value = true
  error.value = message.value = ''
  try {
    if (file.value.size > 4 * 1024 * 1024) throw new Error('Ukuran laporan maksimum 4 MiB.')
    const result = await api.json<{ saved: number; older: number }>(
      `/projects/${props.projectId}/inventory/port-reports`,
      body({ environment: environment.value, source: source.value, content: await file.value.text() }))
    message.value = `${result.saved} observasi disimpan · ${result.older} observasi lebih lama dilewati.`
    if (result.saved) emit('saved')
  } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
</script>
<template>
  <details class="surface"><summary>Impor laporan port dan layanan</summary>
    <form class="form-stack" @submit.prevent="save">
      <label>Environment<input v-model.trim="environment" required maxlength="80" :disabled="busy" placeholder="staging"></label>
      <label>Format laporan<select v-model="source" :disabled="busy"><option value="Naabu">Naabu JSONL</option><option value="Nmap">Nmap XML</option></select></label>
      <label>File laporan<input type="file" required :disabled="busy" :accept="source === 'Nmap' ? '.xml' : '.jsonl,.json,.ndjson'" @change="file = ($event.target as HTMLInputElement).files?.[0]"></label>
      <button class="button secondary" :disabled="busy || !file || !environment">{{ busy ? 'Mengimpor…' : 'Impor port dan layanan' }}</button>
    </form>
    <p v-if="message" role="status">{{ message }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </details>
</template>
