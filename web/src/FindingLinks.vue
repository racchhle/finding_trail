<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useAPI, errorMessage, type Page } from './api'

type Link = { id: string; label: string; primary?: boolean }
const props = defineProps<{ projectId: string; findingId: string; kind: 'assets' | 'findings'; editable: boolean }>()
const emit = defineEmits<{ openFinding: [id: string] }>()
const api = useAPI()
const path = `/projects/${props.projectId}/findings/${props.findingId}/links/${props.kind}`
const linked = ref<Link[]>([])
const choices = ref<Link[]>([])
const moreLinked = ref(false)
const moreChoices = ref(false)
const selecting = ref(false)
const selected = ref('')
const error = ref('')
const busy = ref(false)

async function load(available: boolean, append = false) {
  const items = available ? choices : linked
  const offset = append ? items.value.length : 0
  const page = await api.json<Page<Link>>(`${path}?available=${available}&offset=${offset}`)
  items.value = append ? [...items.value, ...page.items] : page.items
  if (available) moreChoices.value = page.hasMore
  else moreLinked.value = page.hasMore
}

async function run(action: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try { await action() } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
function pick() {
  selecting.value = true
  run(() => load(true))
}
function change(id: string, method: 'PUT' | 'DELETE') {
  run(async () => {
    await api.json(path + '/' + id, { method })
    selected.value = ''
    selecting.value = false
    await load(false)
  })
}
onMounted(() => run(() => load(false)))
</script>

<template>
  <section class="surface form-stack">
    <h2>{{ kind === 'assets' ? 'Aset terdampak' : 'Temuan terkait' }}</h2>
    <p v-if="error" class="error" role="alert">{{ error }}
      <button class="back-link" :disabled="busy" @click="run(() => load(selecting))">Muat ulang</button>
    </p>
    <ul v-if="linked.length" class="record-list">
      <li v-for="item in linked" :key="item.id">
        <button v-if="kind === 'findings'" class="back-link" @click="emit('openFinding', item.id)">{{ item.label }}</button>
        <strong v-else>{{ item.label }}</strong>
        <small v-if="item.primary">Aset utama</small>
        <button v-else-if="editable" class="button secondary" :aria-label="'Lepas kaitan ' + item.label" :disabled="busy" @click="change(item.id, 'DELETE')">Lepas kaitan</button>
      </li>
    </ul>
    <p v-else-if="!busy && !error" class="muted">Belum ada {{ kind === 'assets' ? 'aset terdampak' : 'temuan terkait' }}.</p>
    <button v-if="moreLinked" class="button secondary" :disabled="busy" @click="run(() => load(false, true))">Muat lainnya</button>
    <button v-if="editable && !selecting" class="button secondary" :disabled="busy" @click="pick">{{ kind === 'assets' ? 'Kaitkan aset' : 'Kaitkan temuan' }}</button>
    <form v-if="selecting" class="form-stack" @submit.prevent="change(selected, 'PUT')">
      <label>{{ kind === 'assets' ? 'Pilih aset dalam scope' : 'Pilih temuan dalam proyek' }}
        <select v-model="selected" :disabled="busy">
          <option value="">{{ choices.length || busy ? 'Pilih salah satu' : 'Tidak ada pilihan tersedia' }}</option>
          <option v-for="item in choices" :key="item.id" :value="item.id">{{ item.label }}</option>
        </select>
      </label>
      <button v-if="moreChoices" type="button" class="back-link" :disabled="busy" @click="run(() => load(true, true))">Muat pilihan lainnya</button>
      <div><button class="button primary" :disabled="busy || !selected">Simpan kaitan</button>
      <button type="button" class="button secondary" :disabled="busy" @click="selecting = false; selected = ''">Batal</button></div>
    </form>
  </section>
</template>
