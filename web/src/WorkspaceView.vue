<script setup lang="ts">
import { onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Page, type Project } from './api'
import ProjectView from './ProjectView.vue'
const api = useAPI()
const projects = shallowRef<Project[]>([])
const selected = shallowRef('')
const busy = shallowRef(false)
const error = shallowRef('')
const hasMore = shallowRef(false)
const showCreate = shallowRef(false)
const form = reactive({ name: '', description: '' })
async function load(append = false) {
 busy.value = true; error.value = ''
 try { const page = await api.json<Page<Project>>(`/projects?offset=${append ? projects.value.length : 0}`); projects.value = append ? [...projects.value, ...page.items] : page.items; hasMore.value = page.hasMore }
 catch (e) { error.value = errorMessage(e) } finally { busy.value = false }
}
async function create() {
 busy.value = true; error.value = ''
 try { const result = await api.json<{ id: string }>('/projects', body(form)); form.name = ''; form.description = ''; showCreate.value = false; await load(); selected.value = result.id }
 catch (e) { error.value = errorMessage(e) } finally { busy.value = false }
}
onMounted(() => load())
</script>

<template>
 <template v-if="!selected">
  <div class="section-heading"><div><p class="eyebrow">WORKSPACE</p><h1 class="page-title">Project pengujian</h1><p class="muted">Pilih project untuk mengelola scope dan temuan keamanan.</p></div><button class="button primary" @click="showCreate = !showCreate">{{ showCreate ? 'Batal' : '+ Buat project' }}</button></div>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <form v-if="showCreate" class="surface form-stack" @submit.prevent="create"><h2>Project baru</h2><label>Nama project<input v-model="form.name" required maxlength="120" placeholder="go_mini_commerce" /></label><label>Deskripsi<textarea v-model="form.description" maxlength="4000" placeholder="Tujuan dan batas pengujian" /></label><button class="button primary" :disabled="busy">Simpan project</button></form>
  <p v-if="busy" role="status">Memuat project...</p>
  <div class="project-grid"><button v-for="project in projects" :key="project.id" class="project-card" @click="selected = project.id"><span class="badge">{{ project.role }}</span><h2>{{ project.name }}</h2><p>{{ project.description || 'Belum ada deskripsi.' }}</p><span class="muted">Buka workspace →</span></button></div>
  <div v-if="!busy && !projects.length" class="surface empty"><h2>Belum ada project</h2><p>Buat project pertama, atau tunjukkan QR anggota dari menu akun kepada pentester untuk bergabung.</p></div>
  <button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat project lainnya</button>
 </template>
 <template v-else><button class="back-link" @click="selected = ''; load()">← Semua project</button><ProjectView :key="selected" :project-id="selected" /></template>
</template>

<style scoped>
.project-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,280px),1fr));gap:20px;margin:24px 0}.project-card{background:var(--panel);border:1px solid var(--border);border-radius:14px;text-align:left;padding:28px;cursor:pointer;color:inherit;font:inherit}.project-card:hover{border-color:var(--action)}.project-card p{line-height:1.7;white-space:pre-wrap;overflow-wrap:anywhere}.project-card h2{overflow-wrap:anywhere}
</style>