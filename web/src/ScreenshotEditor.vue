<script setup lang="ts">
import { reactive, shallowRef, useTemplateRef } from 'vue'
const emit = defineEmits<{image:[base64:string]}>()
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')
const loaded = shallowRef(false)
const error = shallowRef('')
const region = reactive({x:0,y:0,width:100,height:30})
let start: {x:number;y:number} | null = null
function publish() { const value = canvas.value?.toDataURL('image/png').split(',')[1] || ''; if (value.length * 0.75 > 2 * 1024 * 1024) { error.value = 'PNG hasil penyamaran melebihi 2 MiB. Gunakan screenshot yang lebih kecil.'; emit('image','') } else { error.value = ''; emit('image',value) } }
async function load(event: Event) {
 const file = (event.target as HTMLInputElement).files?.[0]; loaded.value = false; emit('image',''); error.value = ''
 if (!file) return
 if (!['image/png','image/jpeg'].includes(file.type) || file.size > 2*1024*1024) { error.value = 'Pilih PNG/JPEG maksimal 2 MiB.'; return }
 let bitmap: ImageBitmap | undefined
 try {
  bitmap = await createImageBitmap(file)
  if (bitmap.width > 4096 || bitmap.height > 4096 || bitmap.width * bitmap.height > 4000000) throw new Error('Gambar maksimal 4 juta piksel dan sisi 4096 piksel.')
  const target = canvas.value; if (!target) return
  target.width = bitmap.width; target.height = bitmap.height; target.getContext('2d')?.drawImage(bitmap,0,0); loaded.value = true; publish()
 } catch(e) { error.value = e instanceof Error ? e.message : 'Gambar tidak dapat dibaca.' } finally { bitmap?.close() }
}
function mask() { const ctx = canvas.value?.getContext('2d'); if (!ctx) return; ctx.fillStyle = '#000'; ctx.fillRect(region.x,region.y,region.width,region.height); publish() }
function point(event: PointerEvent) { const target = canvas.value!; const rect = target.getBoundingClientRect(); return {x:Math.round((event.clientX-rect.left)*target.width/rect.width),y:Math.round((event.clientY-rect.top)*target.height/rect.height)} }
function down(event: PointerEvent) { if (!loaded.value) return; start = point(event); canvas.value?.setPointerCapture(event.pointerId) }
function up(event: PointerEvent) { if (!start) return; const end = point(event); region.x = Math.min(start.x,end.x); region.y = Math.min(start.y,end.y); region.width = Math.abs(start.x-end.x); region.height = Math.abs(start.y-end.y); start = null; mask() }
</script>

<template>
 <div class="form-stack"><label>Screenshot PNG/JPEG<input type="file" accept="image/png,image/jpeg" @change="load" /></label><p v-if="error" class="error" role="alert">{{ error }}</p><p class="hint">Samarkan token, cookie, dan data pribadi sebelum menyimpan. Seret pada gambar untuk menutup area dengan warna hitam, atau gunakan koordinat di bawah. Unggah ulang untuk mengulang penyamaran.</p><canvas v-show="loaded" ref="canvas" class="screenshot-canvas" role="img" aria-label="Pratinjau screenshot. Gunakan kontrol area untuk menutup data sensitif." @pointerdown="down" @pointerup="up" @pointercancel="start = null" /><div v-if="loaded" class="form-stack"><div class="form-grid"><label>Posisi X<input v-model.number="region.x" type="number" min="0" /></label><label>Posisi Y<input v-model.number="region.y" type="number" min="0" /></label><label>Lebar area<input v-model.number="region.width" type="number" min="1" /></label><label>Tinggi area<input v-model.number="region.height" type="number" min="1" /></label></div><button type="button" class="button secondary" @click="mask">Tutup area sensitif</button></div></div>
</template>

<style scoped>
.screenshot-canvas{max-width:100%;height:auto;border:1px solid var(--border);touch-action:none;cursor:crosshair;align-self:flex-start}
</style>