<script setup lang="ts">
import { ref,onMounted } from 'vue'
import { useAPI,body,errorMessage,type Page } from './api'
import ScreenshotEditor from './ScreenshotEditor.vue'
import EvidenceImage from './EvidenceImage.vue'
const {path,url}=defineProps<{path:string;url:string}>()
const api=useAPI()
type Entry={id:string;note:string;hasImage:boolean;createdAt:string}
const entries=ref<Entry[]>([]),more=ref(false),show=ref('')
const note=ref(''),image=ref(''),reviewed=ref(false),busy=ref(false),error=ref(''),key=ref(0)
async function load(append=false){
 try {
  const page=await api.json<Page<Entry>>(path+'?offset='+(append?entries.value.length:0))
  entries.value=append?[...entries.value,...page.items]:page.items;more.value=page.hasMore
 } catch(e){error.value=errorMessage(e)}
}
onMounted(()=>load())
async function save(){
 busy.value=true;error.value=''
 try {
  await api.json(path,body({note:note.value,image:image.value,reviewed:reviewed.value}))
  note.value=image.value='';reviewed.value=false;key.value++;await load()
 } catch(e){error.value=errorMessage(e)} finally {busy.value=false}
}
</script>
<template>
 <section><h4>Bukti halaman · {{url}}</h4>
 <ul class="record-list"><li v-for="entry in entries" :key="entry.id">
 <small>{{new Date(entry.createdAt).toLocaleString()}}</small><pre v-if="entry.note">{{entry.note}}</pre>
 <button v-if="entry.hasImage" type="button" class="button secondary" @click="show=entry.id">Lihat screenshot</button>
 <EvidenceImage v-if="show===entry.id" :path="path+'/'+entry.id+'/image'" :title="url" />
 </li></ul>
 <button v-if="more" class="button secondary" @click="load(true)">Muat bukti lainnya</button>
 <details><summary>Tambahkan bukti sesi yang sudah disanitasi</summary>
 <form class="form-stack" @submit.prevent="save">
 <label>Catatan sesi<textarea v-model="note" maxlength="65536" @input="reviewed=false" /></label>
 <ScreenshotEditor :key="key" @image="image=$event; reviewed=false" />
 <label><input v-model="reviewed" type="checkbox" required /> Saya sudah menghapus cookie, token dan data pribadi dari catatan dan screenshot.</label>
 <button class="button primary" :disabled="busy || !reviewed || (!note.trim() && !image)">Simpan bukti halaman</button>
 </form></details><p v-if="error" role="alert">{{error}}</p></section>
</template>
