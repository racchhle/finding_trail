<script setup lang="ts">
import { type Identity } from './api'
defineProps<{identity: Identity | null; signedIn: boolean; busy: boolean; message: string}>()
const emit = defineEmits<{login: []; logout: []; verify: []}>()
</script>

<template>
 <section class="auth-panel" aria-labelledby="access-title" :aria-busy="busy">
  <h2 id="access-title">{{ signedIn ? 'Sesi workspace' : 'Masuk ke FindingTrail' }}</h2>
  <p class="description">{{ signedIn ? 'Periksa koneksi untuk membuka workspace.' : 'Gunakan akun workspace untuk melanjutkan ke Keycloak.' }}</p>
  <p v-if="busy" role="status">Memeriksa sesi...</p>
  <p v-if="message" class="error" role="alert">{{ message }}</p>
  <div v-if="identity" class="identity" role="status">
   <span class="verified">API terverifikasi</span>
   <h3>{{ identity.username || 'Pengguna terautentikasi' }}</h3>
   <p>Login berhasil dan token diterima oleh backend.</p>
   <dl><dt>Identitas</dt><dd>{{ identity.subject }}</dd></dl>
  </div>
  <div class="actions">
   <button v-if="!signedIn" class="button primary" :disabled="busy" @click="emit('login')">Masuk dengan Keycloak</button>
   <template v-else>
    <button class="button primary" :disabled="busy" @click="emit('verify')">Periksa koneksi API</button>
    <button class="button secondary" :disabled="busy" @click="emit('logout')">Keluar</button>
   </template>
  </div>
  <p class="footnote">Akses project mengikuti keanggotaan akunmu.</p>
 </section>
</template>

<style scoped>
.auth-panel { background:#121318; border:1px solid #363943; border-radius:20px; padding:clamp(24px,4vw,36px); box-shadow:0 16px 45px #0000004d; }
.auth-panel h2 { margin-bottom:.5rem; font-size:clamp(1.35rem,2.6vw,1.75rem); }
.auth-panel .description { margin:0; }
.actions > .primary { width:100%; justify-content:center; background:#d8e5f6; border-color:#d8e5f6; color:#101722; }
.actions > .primary:not(:disabled):hover { background:#eef5ff; }
.description,.footnote { color:#adadb5; line-height:1.7; }
.footnote { font-size:.82rem; margin:24px 0 0; }
.actions { display:flex; gap:12px; flex-wrap:wrap; margin-top:28px; }
.button { padding:14px 20px; border-radius:8px; font:inherit; font-weight:650; cursor:pointer; border:1px solid #f2f2f4; }
.primary { background:var(--action); color:#121214; display:flex; align-items:center; justify-content:space-between; gap:24px; }
.secondary { background:var(--panel); color:#f2f2f4; }
.button:disabled { opacity:.6; cursor:wait; }
.button:focus-visible { outline:3px solid #dadade; outline-offset:4px; }
.error { background:#402526; color:#ffd1c5; padding:14px; border-radius:8px; line-height:1.6; }
.identity { padding:20px; background:#202023; border-radius:10px; margin:24px 0; }
.verified { font-size:.75rem; color:#a8e7c9; font-weight:700; }
dd { margin:6px 0 0; overflow-wrap:anywhere; font-family:monospace; font-size:.8rem; }
dt { color:#adadb5; font-size:.8rem; }
</style>
