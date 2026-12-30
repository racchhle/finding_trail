<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { body, errorMessage, useAPI, type Asset } from './api'
import { ownershipLabels, type InventoryOwnership, type OwnershipStatus } from './inventoryOwnership'
import { scanTime } from './scanTypes'

const props = defineProps<{
  projectId: string
  hostname: string
  environment: string
  parent: Asset | null
  ownership: InventoryOwnership
}>()
const emit = defineEmits<{ saved: [status: OwnershipStatus] }>()
const api = useAPI()
const decision = ref<OwnershipStatus | ''>('')
const note = ref('')
const busy = ref(false)
const error = ref('')
const options = computed(() => (Object.keys(ownershipLabels) as OwnershipStatus[])
  .filter(status => status !== props.ownership.status))
watch(() => props.ownership.version, () => { decision.value = '' })

async function save() {
  const status = decision.value
  const reason = note.value.trim()
  if (busy.value || !status || status === props.ownership.status || !reason) return
  busy.value = true
  error.value = ''
  try {
    await api.json('/projects/' + props.projectId + '/inventory/ownership', body({
      hostname: props.hostname,
      environment: props.environment,
      status,
      note: reason,
      version: props.ownership.version,
    }))
    decision.value = ''
    note.value = ''
    emit('saved', status)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="surface ownership-review" aria-labelledby="ownership-review-title">
    <h3 id="ownership-review-title">Verifikasi kepemilikan</h3>
    <p><strong>{{ ownershipLabels[ownership.status] }}</strong></p>
    <dl class="review-facts">
      <div v-if="parent"><dt>Domain terkait dalam scope</dt><dd>{{ parent.value }}</dd></div>
      <div v-if="ownership.sources.length"><dt>Sumber penemuan</dt><dd>{{ ownership.sources.join(' · ') }}</dd></div>
      <div v-if="ownership.reviewedAt"><dt>Peninjauan terakhir</dt><dd>{{ ownership.reviewer }} · {{ scanTime(ownership.reviewedAt) }}</dd></div>
      <div v-if="ownership.note"><dt>Alasan sebelumnya</dt><dd class="review-note">{{ ownership.note }}</dd></div>
    </dl>
    <p class="hint">Gunakan riwayat DNS di bawah dan catatan internal untuk memeriksa siapa yang mengelola aset. Keputusan di sini terpisah dari scope pemindaian.</p>
    <form class="form-stack" @submit.prevent="save">
      <label>Keputusan<select v-model="decision" required :disabled="busy">
        <option disabled value="">Pilih keputusan</option>
        <option v-for="status in options" :key="status" :value="status">{{ status === 'pending' ? 'Buka kembali peninjauan' : ownershipLabels[status] }}</option>
      </select></label>
      <label>Alasan dan bukti<textarea v-model="note" required maxlength="1000" rows="3" :disabled="busy"
        placeholder="Masukkan rujukan inventaris internal atau konfirmasi tim pemilik aset"></textarea></label>
      <button class="button primary" :disabled="busy || !decision || !note.trim()">{{ busy ? 'Menyimpan…' : 'Simpan keputusan' }}</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </section>
</template>

<style scoped>
.ownership-review { margin-block:1rem; }
.review-facts { display:grid; gap:.65rem; grid-template-columns:repeat(auto-fit,minmax(min(100%,13rem),1fr)); }
.review-facts dt { color:var(--muted); font-size:.8rem; }
.review-facts dd { margin:.2rem 0 0; overflow-wrap:anywhere; }
.review-note { white-space:pre-wrap; }
</style>
