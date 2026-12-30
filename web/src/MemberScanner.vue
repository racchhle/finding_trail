<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'

defineProps<{ disabled: boolean }>()
const reading = defineModel<boolean>('reading', { required: true })
const emit = defineEmits<{ found: [subject: string] }>()
const picker = ref<HTMLInputElement>()
const video = ref<HTMLVideoElement>()
const camera = ref(false)
const error = ref('')
let stream: MediaStream | undefined
let timer: number | undefined
let attempt = 0

function stop() {
 attempt++
 window.clearTimeout(timer)
 stream?.getTracks().forEach(track => track.stop())
 stream = undefined
 if (video.value) video.value.srcObject = null
 reading.value = false
 camera.value = false
}
onBeforeUnmount(stop)

function begin() {
 error.value = ''
 emit('found', '')
 reading.value = true
 return ++attempt
}

async function decode(source: CanvasImageSource, width: number, height: number, id: number) {
 const { default: jsQR } = await import('jsqr')
 if (attempt !== id) return
 const scale = Math.min(1, 1600 / Math.max(width, height))
 const canvas = document.createElement('canvas')
 canvas.width = Math.round(width * scale)
 canvas.height = Math.round(height * scale)
 const context = canvas.getContext('2d')!
 context.drawImage(source, 0, 0, canvas.width, canvas.height)
 const pixels = context.getImageData(0, 0, canvas.width, canvas.height)
 const result = jsQR(pixels.data, canvas.width, canvas.height)
 if (!result && camera.value) return
 stop()
 if (!result) {
  error.value = 'QR tidak terbaca. Gunakan gambar yang lebih jelas.'
 } else if (/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(result.data)) {
  emit('found', result.data.toLowerCase())
 } else {
  error.value = 'QR tidak berisi ID anggota yang valid.'
 }
}

async function upload(event: Event) {
 const input = event.target as HTMLInputElement
 const file = input.files?.[0]
 input.value = ''
 if (!file) return
 const id = begin()
 let bitmap: ImageBitmap | undefined
 try {
  bitmap = await createImageBitmap(file)
  await decode(bitmap, bitmap.width, bitmap.height, id)
 } catch {
  if (attempt !== id) return
  stop()
  error.value = 'Gambar gagal dibaca. Coba gambar QR lain.'
 } finally {
  bitmap?.close()
 }
}

function cameraFailed(id: number) {
 if (attempt !== id) return
 stop()
 error.value = 'Kamera tidak tersedia. Periksa izin kamera atau unggah gambar QR.'
}

async function scan(id: number) {
 if (attempt !== id) return
 try {
  const preview = video.value!
  if (preview.readyState >= 2) {
   await decode(preview, preview.videoWidth, preview.videoHeight, id)
  }
  if (attempt === id) timer = window.setTimeout(() => scan(id), 250)
 } catch {
  cameraFailed(id)
 }
}

async function startCamera() {
 const id = begin()
 camera.value = true
 try {
  const media = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } } })
  if (attempt !== id) {
   media.getTracks().forEach(track => track.stop())
   return
  }
  stream = media
  media.getVideoTracks()[0].onended = () => cameraFailed(id)
  video.value!.srcObject = media
  await video.value!.play()
  await scan(id)
 } catch {
  cameraFailed(id)
 }
}
</script>

<template>
 <div>
  <div v-if="!reading" class="qr-actions">
   <button class="button secondary" type="button" :disabled="disabled" @click="startCamera">Pindai QR</button>
   <button class="button secondary" type="button" :disabled="disabled" @click="picker?.click()">Unggah QR</button>
  </div>
  <input ref="picker" hidden type="file" accept="image/*" @change="upload" />
  <video v-show="camera" ref="video" muted playsinline aria-label="Pratinjau kamera" />
  <div v-if="reading" class="qr-actions">
   <span role="status">{{ camera ? 'Arahkan kamera ke QR anggota.' : 'Membaca gambar…' }}</span>
   <button class="button secondary" type="button" @click="stop">Batal</button>
  </div>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
 </div>
</template>

<style scoped>
.qr-actions { display:flex; gap:.6rem; flex-wrap:wrap; align-items:center; }
video { display:block; width:100%; max-height:35vh; margin-bottom:.5rem; }
input[hidden] { display:none; }
</style>
