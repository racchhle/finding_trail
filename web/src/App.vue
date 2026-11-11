<script setup lang="ts">
import { provide } from 'vue'
import { apiKey } from './api'
import { useAuth } from './useAuth'
import AuthPanel from './AuthPanel.vue'
import WorkspaceView from './WorkspaceView.vue'
const { identity, signedIn, busy, message, login, logout, verifyAPI, api } = useAuth()
provide(apiKey, api)
</script>

<template>
 <div class="shell">
  <header class="app-header">
   <a class="brand" href="/"><span class="mark" aria-hidden="true">F/</span>FindingTrail</a>
   <details v-if="identity" class="account"><summary>{{ identity.username }}</summary><div class="account-menu"><p>ID anggota untuk undangan project:</p><code>{{ identity.subject }}</code><button class="button secondary" :disabled="busy" @click="logout">Keluar</button></div></details>
   <span v-else class="muted">Workspace pentest</span>
  </header>
  <main v-if="identity" class="workspace-main"><WorkspaceView /></main>
  <main v-else class="login-main">
   <section><p class="eyebrow">WORKSPACE PENTEST WEB &amp; API</p><h1>Setiap temuan,<br />jelas jejaknya.</h1><p class="lead">Dari bukti awal hingga retest terakhir. Satu tempat untuk mencatat, meninjau, dan menuntaskan temuan keamanan.</p></section>
   <AuthPanel :identity="identity" :signed-in="signedIn" :busy="busy" :message="message" @login="login" @logout="logout" @verify="verifyAPI" />
  </main>
  <footer class="app-footer">FindingTrail · Workspace Pentest</footer>
 </div>
</template>

<style scoped>
.shell{max-width:1440px;margin:auto;padding:24px clamp(16px,4vw,48px);min-height:100dvh;display:flex;flex-direction:column}
.app-header{display:flex;justify-content:space-between;align-items:center;gap:20px;padding-bottom:24px;border-bottom:1px solid var(--border)}
.brand{display:flex;align-items:center;gap:12px;color:inherit;text-decoration:none;font-size:1.2rem;font-weight:750}.mark{display:grid;place-items:center;width:38px;height:38px;background:var(--green);color:white;border-radius:9px}
.workspace-main{flex:1;padding:32px 0}.login-main{flex:1;display:grid;grid-template-columns:1fr 1fr;gap:60px;align-items:center;padding:64px 0}
h1{font-size:clamp(2.6rem,5vw,4.4rem);line-height:1.08;letter-spacing:-.055em}.lead{color:var(--muted);max-width:440px;line-height:1.8}
.account{position:relative}.account summary{cursor:pointer}.account-menu{position:absolute;right:0;top:30px;padding:20px;background:white;border:1px solid var(--border);border-radius:12px;width:min(350px,85vw);z-index:5;box-shadow:0 12px 40px #0001}.account-menu code{display:block;overflow-wrap:anywhere;font-size:.8rem;margin-bottom:20px}
.app-footer{color:var(--muted);font-size:.75rem;padding-top:20px;border-top:1px solid var(--border)}
@media(max-width:760px){.login-main{grid-template-columns:1fr;gap:30px;padding:32px 0}}
</style>