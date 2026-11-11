<script setup lang="ts">
import { type Identity } from './api'
defineProps<{identity: Identity | null; signedIn: boolean; busy: boolean; message: string}>()
const emit = defineEmits<{login: []; logout: []; verify: []}>()
</script>

<template>
 <section class="auth-panel" aria-labelledby="access-title" :aria-busy="busy">
  <span class="eyebrow">AKSES WORKSPACE</span>
  <h2 id="access-title">{{ signedIn ? 'Sesi workspace' : 'Mulai dengan akses aman.' }}</h2>
  <p class="description">Masuk melalui Keycloak untuk menghubungkan identitasmu dengan FindingTrail.</p>
  <p v-if="busy" role="status">Memeriksa sesi...</p>
  <p v-if="message" class="error" role="alert">{{ message }}</p>
  <div v-if="identity" class="identity" role="status">
   <span class="verified">API terverifikasi</span>
   <h3>{{ identity.username || 'Pengguna terautentikasi' }}</h3>
   <p>Login berhasil dan token diterima oleh backend.</p>
   <dl><dt>Identitas</dt><dd>{{ identity.subject }}</dd></dl>
  </div>
  <div class="actions">
   <button v-if="!signedIn" class="button primary" :disabled="busy" @click="emit('login')">Masuk dengan Keycloak <span aria-hidden="true">↗</span></button>
   <template v-else>
    <button class="button primary" :disabled="busy" @click="emit('verify')">Periksa koneksi API</button>
    <button class="button secondary" :disabled="busy" @click="emit('logout')">Keluar</button>
   </template>
  </div>
  <p class="footnote">Akses project mengikuti keanggotaan akunmu.</p>
 </section>
</template>

<style scoped>
.auth-panel { background:#fff; border:1px solid #d9e3de; border-radius:20px; padding:clamp(24px,4vw,44px); box-shadow:0 16px 45px #15382a08; }
.description,.footnote { color:#56645e; line-height:1.7; }
.footnote { font-size:.82rem; margin:24px 0 0; }
.actions { display:flex; gap:12px; flex-wrap:wrap; margin-top:28px; }
.button { padding:14px 20px; border-radius:8px; font:inherit; font-weight:650; cursor:pointer; border:1px solid #184b38; }
.primary { background:#184b38; color:white; display:flex; align-items:center; justify-content:space-between; gap:24px; }
.secondary { background:white; color:#184b38; }
.button:disabled { opacity:.6; cursor:wait; }
.button:focus-visible { outline:3px solid #b76c2e; outline-offset:4px; }
.error { background:#fff0ec; color:#8c3023; padding:14px; border-radius:8px; line-height:1.6; }
.identity { padding:20px; background:#f0f6f2; border-radius:10px; margin:24px 0; }
.verified { font-size:.75rem; color:#20533c; font-weight:700; }
dd { margin:6px 0 0; overflow-wrap:anywhere; font-family:monospace; font-size:.8rem; }
dt { color:#56645e; font-size:.8rem; }
</style>