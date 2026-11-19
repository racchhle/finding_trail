<script setup lang="ts">
import { computed, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Asset } from './api'
import { scanDays, type ScanSchedule } from './scanTypes'
const { projectId, assets, schedule } = defineProps<{ projectId: string; assets: Asset[]; schedule: ScanSchedule | null }>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const api = useAPI()
const form = reactive({
 assetIds: schedule ? [...new Set(schedule.targets.map(t => t.asset.id))] : [] as string[],
 frequency: schedule?.frequency || 'daily', clock: schedule?.clock || '09:00',
 weekday: schedule?.weekday ?? 1, enabled: schedule?.enabled ?? false,
})
const options = computed(() => [...new Map([...assets, ...(schedule?.targets.map(t => t.asset) || [])].map(a => [a.id, a])).values()])
const busy = shallowRef(false), error = shallowRef('')
async function save() {
 busy.value = true; error.value = ''
 try {
  const input = { ...form, profileId: 'http-baseline-v1', version: schedule?.version ?? 0 }
  await api.json('/projects/' + projectId + '/scan-schedules' + (schedule ? '/' + schedule.id : ''), { ...body(input), method: schedule ? 'PUT' : 'POST' })
  emit('saved')
 } catch (e) { error.value = errorMessage(e) } finally { busy.value = false }
}
</script>

<template>
 <form class="surface schedule-editor" @submit.prevent="save" :aria-busy="busy">
  <h3>{{ schedule ? 'Ubah jadwal' : 'Jadwal baru' }}</h3>
  <p class="hint">Profil HTTP baseline · Zona waktu Asia/Jakarta (WIB). Scan aktif sebelumnya diselesaikan sebelum scan berikutnya.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <fieldset :disabled="busy"><legend>Aset untuk jadwal ini</legend>
   <label v-for="asset in options" :key="asset.id" class="asset-option"><input type="checkbox" :value="asset.id" v-model="form.assetIds" /> <span>{{ asset.value }} <small class="muted">· {{ asset.environment }}</small></span></label>
  </fieldset>
  <div class="form-grid">
   <label>Frekuensi<select v-model="form.frequency" :disabled="busy"><option value="daily">Setiap hari</option><option value="weekly">Setiap minggu</option></select></label>
   <label>Jam (WIB)<input type="time" v-model="form.clock" required :disabled="busy" /></label>
   <label v-if="form.frequency === 'weekly'">Hari<select v-model.number="form.weekday" :disabled="busy"><option v-for="(day, index) in scanDays" :key="day" :value="index">{{ day }}</option></select></label>
  </div>
  <label class="asset-option"><input type="checkbox" v-model="form.enabled" :disabled="busy" /> Aktifkan jadwal setelah disimpan</label>
  <div class="actions"><button class="button primary" :disabled="busy || !form.assetIds.length || form.assetIds.length > 10">Simpan jadwal</button><button type="button" class="button secondary" :disabled="busy" @click="emit('cancel')">Batal</button></div>
 </form>
</template>

<style scoped>
.schedule-editor{margin-top:20px}.asset-option{display:flex;align-items:flex-start;gap:8px;margin:8px 0;overflow-wrap:anywhere}.asset-option input{width:auto;flex-shrink:0;margin-top:4px}fieldset{border:1px solid var(--border);border-radius:8px;padding:12px 16px;max-height:240px;overflow:auto;margin:16px 0}legend{font-weight:600}.actions{display:flex;gap:12px;flex-wrap:wrap;margin-top:20px}
</style>
