<script setup lang="ts">
import { onUnmounted, ref, shallowRef } from 'vue'
import { errorMessage, type Asset } from './api'
import { packageAdvisories, type InventoryPackage } from './packageAdvisories'

defineProps<{ asset: Asset }>()
const ecosystem = ref('npm'), name = ref(''), version = ref('')
const error = ref(''), busy = ref(false)
const result = shallowRef<{ pkg: InventoryPackage; matches: Awaited<ReturnType<typeof packageAdvisories>> }>()
let controller: AbortController | undefined
onUnmounted(() => controller?.abort())

async function check() {
 if (busy.value || !name.value.trim() || !version.value.trim()) return
 const pkg = { ecosystem: ecosystem.value, name: name.value.trim(), version: version.value.trim() }
 controller = new AbortController()
 busy.value = true
 error.value = ''
 result.value = undefined
 const timer = setTimeout(() => controller?.abort(), 60000)
 try {
  result.value = { pkg, matches: await packageAdvisories(pkg, controller.signal) }
 } catch (e) {
  error.value = controller.signal.aborted ? 'Pemeriksaan melewati batas waktu. Coba kembali.' : errorMessage(e)
 } finally {
  clearTimeout(timer)
  busy.value = false
 }
}
</script>

<template>
 <details class="surface">
  <summary><strong>Periksa CVE · {{ asset.value }}</strong> · {{ asset.environment }}</summary>
  <form @submit.prevent="check">
   <p class="hint">Masukkan paket yang terpasang pada aset ini. Ekosistem, nama paket, dan versi akan dikirim ke OSV.</p>
   <label>Ekosistem <select v-model="ecosystem" :disabled="busy"><option v-for="item in ['npm','PyPI','Go','Maven','Packagist','NuGet','RubyGems','crates.io']" :key="item">{{ item }}</option></select></label>
   <label>Nama paket <input v-model.trim="name" maxlength="256" required :disabled="busy" /></label>
   <label>Versi terpasang <input v-model.trim="version" maxlength="100" required :disabled="busy" /></label>
   <button class="button secondary" :disabled="busy || !name || !version">{{ busy ? 'Memeriksa…' : 'Periksa CVE' }}</button>
  </form>
  <p v-if="error" role="alert" class="error">{{ error }}</p>
  <div v-if="result">
   <p role="status"><strong>{{ result.pkg.ecosystem }} · {{ result.pkg.name }} {{ result.pkg.version }}</strong> · {{ result.matches.length ? result.matches.length + ' CVE perlu verifikasi' : 'Tidak ada kecocokan CVE di OSV untuk input ini.' }}</p>
   <ul v-if="result.matches.length" class="record-list"><li v-for="match in result.matches" :key="match.id">
    <a :href="'https://www.cve.org/CVERecord?id=' + match.id" target="_blank" rel="noreferrer">{{ match.id }}</a>
    <span v-if="match.summary">{{ match.summary }}</span>
    <small v-if="match.fixes.size">Versi perbaikan yang tercatat dalam advisori: {{ [...match.fixes].join(', ') }}</small>
   </li></ul>
  </div>
 </details>
</template>
