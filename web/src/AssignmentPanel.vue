<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Finding, type Member, type Page } from './api'
const { projectId, finding, disabled = false } = defineProps<{projectId:string;finding:Finding;disabled?:boolean}>()
const emit = defineEmits<{changed:[];busy:[value:boolean]}>()
const api = useAPI()
const members = shallowRef<Member[]>([])
const hasMore = shallowRef(false)
const loading = shallowRef(false)
const pending = shallowRef(false)
const error = shallowRef('')
const form = reactive({ assignedTo: finding.assignedTo, note: '' })
const developers = computed(() => members.value.filter(m => m.role === 'developer'))
const currentLoaded = computed(() => developers.value.some(m => m.subject === finding.assignedTo))
async function load() { loading.value = true; error.value = ''; try { const page = await api.json<Page<Member>>(`/projects/${projectId}/members?limit=100&offset=${members.value.length}`); members.value = [...members.value,...page.items]; hasMore.value = page.hasMore } catch(e) { error.value = errorMessage(e) } finally { loading.value = false } }
async function save() {
 pending.value = true; error.value = ''; emit('busy',true)
 try { await api.json(`/projects/${projectId}/findings/${finding.id}/assignment`, {...body({...form,expectedVersion:finding.workflowVersion}),method:'PUT'}); emit('changed') }
 catch(e) { error.value = errorMessage(e) } finally { pending.value = false; emit('busy',false) }
}
onMounted(load)
</script>

<template>
 <form class="surface form-stack" @submit.prevent="save"><h2>Penugasan developer</h2><p class="hint">Penugasan baru mempertahankan riwayat. Developer yang ditugaskan perlu mencatat perbaikannya sebelum meminta retest.</p><p v-if="error" class="error" role="alert">{{ error }}</p><button v-if="error" type="button" class="button secondary" :disabled="disabled || pending" @click="emit('changed')">Muat ulang detail</button><label>Developer penanggung jawab<select v-model="form.assignedTo" required :disabled="disabled || loading || pending"><option value="">Pilih developer project</option><option v-if="finding.assignedTo && !currentLoaded" :value="finding.assignedTo">{{ finding.assignedTo }} (penanggung jawab saat ini)</option><option v-for="member in developers" :key="member.subject" :value="member.subject">{{ member.subject }}</option></select></label><button v-if="hasMore" type="button" class="button secondary" :disabled="disabled || loading || pending" @click="load">Muat developer lainnya</button><label>Catatan penugasan<textarea v-model="form.note" maxlength="4000" :disabled="disabled || pending" /></label><button class="button primary" :aria-busy="pending" :disabled="disabled || loading || pending || !form.assignedTo || form.assignedTo === finding.assignedTo">Simpan penugasan</button></form>
</template>