<script setup lang="ts">
import { onMounted, reactive, shallowRef } from 'vue'
import { useAPI, body, errorMessage, type Page } from './api'
import ScreenshotEditor from './ScreenshotEditor.vue'
import EvidenceImage from './EvidenceImage.vue'
const { projectId, findingId, editable } = defineProps<{projectId:string;findingId:string;editable:boolean}>()
const api = useAPI()
type Evidence = {id:string;kind:string;title:string;text:string;mime:string}
const evidence = shallowRef<Evidence[]>([])
const busy = shallowRef(false)
const error = shallowRef('')
const hasMore = shallowRef(false)
const previewReady = shallowRef(false)
const editorKey = shallowRef(0)
const shownImages = shallowRef<string[]>([])
const form = reactive({kind:'request_response',title:'',text:'',image:'',reviewed:false})
const path = `/projects/${projectId}/findings/${findingId}/evidence`
async function load(append = false) { try { const page = await api.json<Page<Evidence>>(path+`?offset=${append ? evidence.value.length : 0}`); evidence.value = append ? [...evidence.value,...page.items] : page.items; hasMore.value = page.hasMore } catch(e) { error.value = errorMessage(e) } }
function invalidate() { previewReady.value = false; form.reviewed = false }
function changeKind() { invalidate(); form.text = ''; form.image = ''; editorKey.value++ }
function imageReady(value: string) { form.image = value; previewReady.value = Boolean(value); form.reviewed = false }
async function preview() { busy.value = true; error.value = ''; try { const result = await api.json<{text:string}>('/redactions',body({text:form.text})); form.text = result.text; previewReady.value = true; form.reviewed = false } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
async function save() { busy.value = true; error.value = ''; try { await api.json(path,body(form)); form.title = ''; form.text = ''; form.image = ''; form.reviewed = false; previewReady.value = false; editorKey.value++; await load() } catch(e) { error.value = errorMessage(e) } finally { busy.value = false } }
onMounted(() => load())
</script>

<template>
 <section class="surface"><h2>Bukti dan peninjauan</h2><p v-if="error" class="error" role="alert">{{ error }}</p><p v-if="!evidence.length" class="muted">Belum ada bukti tersimpan.</p><ul class="record-list"><li v-for="item in evidence" :key="item.id"><span class="badge">{{ item.kind }}</span><strong>{{ item.title }}</strong><pre v-if="item.text">{{ item.text }}</pre><template v-if="item.mime"><button v-if="!shownImages.includes(item.id)" class="button secondary" @click="shownImages = [...shownImages,item.id]">Lihat screenshot</button><EvidenceImage v-else :path="path+'/'+item.id+'/file'" :title="item.title" /></template></li></ul><button v-if="hasMore" class="button secondary" @click="load(true)">Muat bukti lainnya</button>
  <form v-if="editable" class="form-stack evidence-form" @submit.prevent="save"><h3>Tambahkan bukti</h3><div class="form-grid"><label>Jenis bukti<select v-model="form.kind" @change="changeKind"><option value="request_response">Request / response</option><option value="sqlmap">Ringkasan sqlmap</option><option value="note">Catatan bukti</option><option value="screenshot">Screenshot</option></select></label><label>Judul bukti<input v-model="form.title" required maxlength="160" /></label></div>
   <template v-if="form.kind !== 'screenshot'"><label>{{ previewReady ? 'Tinjau hasil penyamaran; edit data pribadi bila perlu' : 'Isi bukti teks' }}<textarea v-model="form.text" required maxlength="65536" rows="8" @input="invalidate" /></label><p class="hint">Header autentikasi, cookie, dan pola token umum disamarkan otomatis. Periksa juga data pribadi dan rahasia pada format lain. Teks asli tidak disimpan oleh fitur pratinjau.</p><button type="button" class="button secondary" :disabled="busy || !form.text" @click="preview">Samarkan dan pratinjau</button></template>
   <ScreenshotEditor v-else :key="editorKey" @image="imageReady" />
   <label class="checkbox"><input v-model="form.reviewed" type="checkbox" :disabled="!previewReady" required />Saya sudah meninjau bukti dan menyamarkan kredensial serta data pribadi yang tidak diperlukan.</label><button class="button primary" :disabled="busy || !previewReady || !form.reviewed">{{ busy ? 'Menyimpan...' : 'Simpan bukti yang ditinjau' }}</button>
  </form>
 </section>
</template>

<style scoped>.evidence-form{border-top:1px solid var(--border);padding-top:24px;margin-top:24px}</style>