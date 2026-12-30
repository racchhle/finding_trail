<script setup lang="ts">
import { computed } from 'vue'
import type { Service } from './InventoryServiceRows.vue'
import { scanTime } from './scanTypes'

const props = defineProps<{ details: Partial<Service>; observedAt: string }>()
const expiry = computed(() => {
  const timestamp = Date.parse(props.details.expiresAt || '')
  if (!Number.isFinite(timestamp)) return 'Belum tercatat'
  const remaining = timestamp - Date.now()
  if (remaining <= 0) return 'Kedaluwarsa'
  const days = Math.ceil(remaining / 86400000)
  return days <= 30 ? `Segera perbarui · tersisa ${days} hari` : `Tersisa ${days} hari`
})
</script>

<template>
  <section class="tls-audit">
    <h3>Audit konfigurasi TLS</h3>
    <p>Koneksi HTTPS yang tercatat pada {{ scanTime(observedAt) }}. Server dapat mendukung versi dan cipher lain.</p>
    <dl>
      <div><dt>Versi yang digunakan</dt><dd>{{ details.tlsVersion || 'Belum tercatat' }} <small v-if="['TLS 1.0', 'TLS 1.1', 'SSLv3'].includes(details.tlsVersion || '')">· versi lama</small></dd></div>
      <div><dt>Cipher yang digunakan</dt><dd>{{ details.cipherSuite || 'Belum tercatat' }}</dd><small v-if="details.insecureCipher">Cipher lemah · tinjau konfigurasi server</small></div>
      <div><dt>Rantai sertifikat saat koneksi</dt><dd>{{ details.chainVerified ? 'Terverifikasi' : details.chainVerified === false ? 'Verifikasi belum terkonfirmasi' : 'Belum tercatat' }}</dd></div>
      <div><dt>Masa berlaku sertifikat yang tercatat</dt><dd>{{ expiry }}</dd><small v-if="details.expiresAt">{{ scanTime(details.expiresAt) }}</small></div>
    </dl>
    <p v-if="!details.tlsVersion">Gunakan pemeriksaan httpx di atas untuk memperbarui data TLS.</p>
  </section>
</template>

<style scoped>
.tls-audit { border: 1px solid var(--border); border-radius: 8px; padding: 1rem; }
h3, dd { margin: 0; }
p, dt, small { color: var(--muted); font-size: .8rem; }
dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 13rem), 1fr)); gap: 1rem; }
dd { overflow-wrap: anywhere; margin-top: .25rem; }
</style>
