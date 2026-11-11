<script setup lang="ts">
import { onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Asset, type Page } from './api'
const { projectId, editable } = defineProps<{ projectId: string; editable: boolean }>()
const api = useAPI()
const assets = shallowRef<Asset[]>([])
const hasMore = shallowRef(false)
const busy = shallowRef(false)
const error = shallowRef('')
const form = reactive({ kind: 'domain', value: '', environment: 'staging', ports: '', path: '' })
async function load(append = false) { busy.value = true; error.value = ''; try { const page = await api.json<Page<Asset>>(`/projects/${projectId}/assets?offset=${append ? assets.value.length : 0}`); assets.value = append ? [...assets.value,...page.items] : page.items; hasMore.value = page.hasMore } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
async function save() { busy.value = true; error.value = ''; try { await api.json(`/projects/${projectId}/assets`,body(form)); form.value = ''; await load() } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
onMounted(() => load())
</script>

<template>
 <div class="two-columns">
  <section class="surface"><h2>Aset dalam scope</h2><p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="busy" role="status">Memproses scope...</p><p v-if="!busy && !assets.length" class="muted">Belum ada aset. Daftarkan aset sebelum mencatat temuan.</p><ul class="record-list"><li v-for="asset in assets" :key="asset.id"><span class="badge">{{ asset.kind }}</span><strong>{{ asset.value }}</strong><span class="muted">{{ asset.environment }} · Port {{ asset.ports || 'tidak dibatasi' }} · Path {{ asset.path || '/' }}</span></li></ul><button v-if="hasMore" class="button secondary" :disabled="busy" @click="load(true)">Muat aset lainnya</button></section>
  <form v-if="editable" class="surface form-stack" @submit.prevent="save"><h2>Tambahkan aset</h2><label>Jenis aset<select v-model="form.kind"><option value="ip">IP</option><option value="domain">Domain</option><option value="subdomain">Subdomain</option><option value="api">URL API</option></select></label><label>Alamat aset<input v-model="form.value" required maxlength="2000" placeholder="api.example.test" /></label><p class="hint">URL API menggunakan http/https tanpa kredensial, query, atau fragment. Tidak ada pemindaian otomatis.</p><label>Environment<input v-model="form.environment" required maxlength="80" /></label><div class="form-grid"><label>Port yang diizinkan<input v-model="form.ports" maxlength="200" placeholder="443,8443" /></label><label>Batas path<input v-model="form.path" maxlength="1000" placeholder="/api" /></label></div><button class="button primary" :disabled="busy">Simpan aset</button></form>
 </div>
</template>