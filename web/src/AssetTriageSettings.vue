<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { body, errorMessage, useAPI, type Member, type Page } from './api'
import { criticalityLabels, exposureLabels, type AssetTriage } from './findingTriage'

const { projectId, assetId } = defineProps<{projectId: string; assetId: string}>()
const api = useAPI()
const endpoint = '/projects/' + projectId + '/assets/' + assetId + '/triage'
const form = ref<AssetTriage>()
const members = shallowRef<Member[]>([])
const more = shallowRef(false)
const loading = shallowRef(false)
const saving = shallowRef(false)
const error = shallowRef('')
const message = shallowRef('')
const memberPage = (offset: number) => api.json<Page<Member>>('/projects/' + projectId + '/members?limit=100&offset=' + offset)

async function load(append = false) {
  loading.value = true
  error.value = ''
  try {
    const [policy, page] = await Promise.all([
      append ? undefined : api.json<AssetTriage>(endpoint),
      memberPage(append ? members.value.length : 0),
    ])
    if (policy) form.value = policy
    members.value = append ? [...members.value, ...page.items] : page.items
    more.value = page.hasMore
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}
async function save() {
  if (!form.value || loading.value || saving.value) return
  saving.value = true
  error.value = message.value = ''
  try {
    form.value = await api.json<AssetTriage>(endpoint, { ...body(form.value), method: 'PUT' })
    message.value = 'Pengaturan triase disimpan.'
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <div>
    <p v-if="loading" role="status">Memuat pengaturan triase…</p>
    <p v-if="error" class="error" role="alert">{{ error }} <button class="back-link" type="button" :disabled="loading || saving" @click="load()">Muat ulang</button></p>
    <form v-if="form" class="form-stack" @submit.prevent="save">
      <div class="triage-fields">
        <label>Kekritisan aset<select v-model="form.criticality" :disabled="loading || saving">
          <option v-for="(label, value) in criticalityLabels" :key="value" :value="value">{{ label }}</option>
        </select></label>
        <label>Keterpaparan aset<select v-model="form.exposure" :disabled="loading || saving">
          <option v-for="(label, value) in exposureLabels" :key="value" :value="value">{{ label }}</option>
        </select></label>
        <label>Developer penanggung jawab<select v-model="form.owner" :disabled="loading || saving">
          <option value="">Pilih saat menyiapkan temuan</option>
          <option v-if="form.owner && !members.some(member => member.subject === form!.owner)" :value="form.owner">{{ form.owner }}</option>
          <template v-for="member in members" :key="member.subject">
            <option v-if="member.role === 'developer'" :value="member.subject">{{ member.subject }}</option>
          </template>
        </select></label>
      </div>
      <button v-if="more" class="button secondary" type="button" :disabled="loading || saving" @click="load(true)">Muat developer lainnya</button>
      <p class="hint">Gunakan data akses aset yang diketahui untuk menentukan keterpaparan. Saat temuan dikonfirmasi, developer aset dipilih otomatis apabila draf belum punya penanggung jawab.</p>
      <button class="button primary" type="submit" :disabled="loading || saving">{{ saving ? 'Menyimpan…' : 'Simpan pengaturan triase' }}</button>
      <p v-if="message" role="status">{{ message }}</p>
    </form>
  </div>
</template>

<style scoped>
.triage-fields { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,13rem),1fr)); gap:.75rem; }
</style>
