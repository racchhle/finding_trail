<script setup lang="ts">
import MemberScanner from './MemberScanner.vue'
import { onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Member, type Page } from './api'
const { projectId, editable } = defineProps<{ projectId: string; editable: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const api = useAPI()
const members = shallowRef<Member[]>([])
const hasMore = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
const reading = shallowRef(false)
const form = reactive({ subject: '', role: 'developer' })
async function load(append = false) { busy.value = true; try { const page = await api.json<Page<Member>>(`/projects/${projectId}/members?offset=${append ? members.value.length : 0}`); members.value = append ? [...members.value,...page.items] : page.items; hasMore.value = page.hasMore } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
async function save() { busy.value = true; error.value = ''; try { await api.json(`/projects/${projectId}/members`,body(form)); form.subject = ''; await load(); emit('changed') } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
onMounted(() => load())
</script>

<template>
 <div class="two-columns"><section class="surface"><h2>Anggota project</h2><p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memuat anggota...</p><ul class="record-list"><li v-for="member in members" :key="member.subject"><span class="badge">{{ member.role }}</span><code>{{ member.subject }}</code></li></ul><button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat anggota lainnya</button></section>
  <form v-if="editable" class="surface form-stack" @submit.prevent="!reading && !busy && save()">
   <h2>Tambah atau ubah anggota</h2>
   <p class="hint">Pindai QR dari menu akun anggota atau masukkan ID secara manual.</p>
   <MemberScanner :key="projectId" :disabled="busy" v-model:reading="reading" @found="form.subject = $event" />
   <label>ID anggota<input v-model="form.subject" required maxlength="36" :disabled="reading || busy" placeholder="UUID identitas pengguna" /></label>
   <label>Peran<select v-model="form.role" :disabled="busy"><option value="developer">Developer</option><option value="pentester">Pentester</option></select></label>
   <button class="button primary" :disabled="busy || reading">Simpan keanggotaan</button>
  </form>
 </div>
</template>