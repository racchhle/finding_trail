<script setup lang="ts">
import { ref } from 'vue'
import { body,errorMessage,useAPI } from './api'
const props=defineProps<{projectId:string}>()
const emit=defineEmits<{saved:[]}>()
const api=useAPI()
const input=ref(''),busy=ref(false),error=ref(''),message=ref('')
const example=JSON.stringify({hostname:'portal.example.test',environment:'staging',port:443,observedAt:'2026-01-15T09:00:00Z',status:200,ips:['192.0.2.12'],asn:'AS64512',provider:'Contoh',title:'Portal',technologies:['Vue'],issuer:'Contoh CA',certificateName:'portal.example.test',expiresAt:'2027-01-15T00:00:00Z'},null,2)
async function save() {
  busy.value=true; error.value=''; message.value=''
  try {
    let record
    try { record=JSON.parse(input.value) } catch { throw new Error('Periksa format JSON observasi.') }
    const saved=await api.json<{hostname:string;port:number}>(`/projects/${props.projectId}/inventory/services`,body(record))
    message.value=`Observasi ${saved.hostname}:${saved.port} disimpan.`; input.value=''; emit('saved')
  } catch(e) {error.value=errorMessage(e)} finally {busy.value=false}
}
</script>
<template>
  <details class="surface"><summary>Impor detail layanan</summary>
    <form class="form-stack" @submit.prevent="save">
      <label>Observasi JSON<textarea v-model="input" rows="6" required :placeholder="example" /></label>
      <p class="hint">Satu observasi per hostname, environment, dan port. Sertakan observedAt dengan zona waktu. Observasi terbaru menggantikan detail sebelumnya. Kolom thumbnail opsional menerima data URL PNG/JPEG hingga 640 × 480 piksel dan 32 KiB.</p>
      <button class="button secondary" :disabled="busy">Simpan detail layanan</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="message" role="status">{{ message }}</p>
  </details>
</template>
