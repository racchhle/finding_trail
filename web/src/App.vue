<script setup lang="ts">
import MemberIdentity from './MemberIdentity.vue'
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
  <header id="findingtrail-top" class="app-header">
   <a class="brand" href="/" aria-label="FindingTrail, beranda">
    <span class="mark" aria-hidden="true">F/</span>
    <span>FindingTrail</span>
   </a>
   <details v-if="identity" class="account">
    <summary>
     <span class="account-avatar" aria-hidden="true">{{ identity.username.trim().slice(0, 1).toUpperCase() || 'F' }}</span>
     <span class="account-name">{{ identity.username || 'Akun pengguna' }}</span>
     <span class="account-chevron" aria-hidden="true"></span>
    </summary>
    <div class="account-menu">
     <MemberIdentity :key="identity.subject" :subject="identity.subject" />
     <button class="button secondary" :aria-busy="busy" :disabled="busy" @click="logout">Keluar</button>
    </div>
   </details>
  </header>
  <main v-if="identity" class="workspace-main"><WorkspaceView /></main>
  <main v-else class="login-main">
   <section class="login-story">
    <div class="login-copy"><h1>Workspace pengujian keamanan</h1><p class="lead">Petakan aset, tinjau hasil scan, dan lacak perbaikan temuan dalam satu proyek.</p></div>
    <div class="login-visual" aria-hidden="true">
     <span class="orbit outer"></span><span class="orbit middle"></span><span class="orbit inner"></span>
     <span class="visual-mark">F/</span><span class="locator first"></span><span class="locator second"></span><span class="locator third"></span>
    </div>
   </section>
   <AuthPanel :identity="identity" :signed-in="signedIn" :busy="busy" :message="message" @login="login" @logout="logout" @verify="verifyAPI" />
  </main>
  <footer class="app-footer">
   <span>FindingTrail <span class="footer-divider" aria-hidden="true">/</span> Workspace pentest</span>
   <a href="#findingtrail-top">Kembali ke atas <span aria-hidden="true">↑</span></a>
  </footer>
 </div>
</template>

<style scoped>
.shell{max-width:1440px;margin:auto;padding:24px clamp(16px,4vw,48px);min-height:100dvh;display:flex;flex-direction:column}
.workspace-main{flex:1;padding:32px 0}.login-main{flex:1;display:grid;grid-template-columns:1fr 1fr;gap:60px;align-items:center;padding:64px 0}
h1{font-size:clamp(2.6rem,5vw,4.4rem);line-height:1.08;letter-spacing:-.055em}.lead{color:var(--muted);max-width:440px;line-height:1.8}
@media(max-width:760px){.login-main{grid-template-columns:1fr;gap:30px;padding:32px 0}}
.login-main {
 width: min(100%, 1080px);
 margin-inline: auto;
 grid-template-columns: minmax(0,1.38fr) minmax(0,1fr);
 gap: clamp(1.5rem,4vw,3.75rem);
 align-items: center;
}
.login-story {
 background: #101115;
 border: 1px solid #303139;
 border-radius: 20px;
 overflow: hidden;
}
.login-copy { padding: clamp(1.25rem,4vw,2.75rem); position: relative; z-index: 1; }
.login-copy h1 { max-width: 16ch; margin: 0 0 1rem; font-size: clamp(2rem,4.4vw,3.9rem); }
.login-copy .lead { margin: 0; }
.login-visual {
 position: relative;
 height: clamp(10rem,18vw,15rem);
 overflow: hidden;
 border-top: 1px solid #303139;
 background:
  radial-gradient(ellipse at 50% 51%, #263a52 0%, transparent 65%),
  linear-gradient(#2b2d36 1px,transparent 1px),
  linear-gradient(90deg,#2b2d36 1px,transparent 1px), #0c0e13;
 background-size: auto, 28px 28px, 28px 28px;
 background-position: center;
}
.orbit { position: absolute; inset: 50% auto auto 50%; translate: -50% -50%; aspect-ratio: 1; border-radius: 50%; border: 1px solid #7894b356; }
.outer { width: 19rem; }.middle { width: 13rem; }.inner { width: 7.5rem; }
.visual-mark {
 position: absolute; inset: 50% auto auto 50%; translate: -50% -50%;
 display: grid; place-items: center; width: 4.5rem; aspect-ratio: 1;
 border-radius: 1.1rem; border: 1px solid #92a9c7;
 background: #d8e5f6; color: #101722; box-shadow: 0 0 2rem #89b9f044;
 font: 750 2rem ui-monospace,monospace;
}
.locator { position: absolute; width: .45rem; height: .45rem; border-radius: 50%; background: #a6ceff; box-shadow: 0 0 10px #89b9f0; translate: -50% -50%; }
.first { left: calc(50% - 6rem); top: calc(50% + 2.5rem); }
.second { left: calc(50% + 3rem); top: calc(50% - 2.25rem); }
.third { left: calc(50% + 9rem); top: calc(50% + 3rem); }
@media(max-width:760px){
 .login-main { grid-template-columns: minmax(0,1fr); gap: 1rem; }
 .login-visual { height: 7.5rem; }
 .login-copy h1 { max-width: 16ch; }
}

.app-header {
 position: relative;
 display: flex;
 justify-content: space-between;
 align-items: center;
 gap: .75rem;
 min-height: 3.75rem;
 padding: .55rem clamp(.7rem,2.2vw,1.25rem);
 background: #111216;
 border: 1px solid #303139;
 border-radius: 13px;
 z-index: 2;
}
.brand { display:flex; align-items:center; gap:.65rem; color:inherit; text-decoration:none; font-size:1.05rem; font-weight:750; }
.mark { display:grid; place-items:center; width:2.15rem; aspect-ratio:1; background:#d8e5f6; color:#101722; border-radius:8px; font-family:ui-monospace,monospace; }
.account { position:relative; min-width:0; }
.account summary {
 display:flex;
 align-items:center;
 gap:.55rem;
 padding:.28rem .55rem .28rem .3rem;
 border:1px solid #373944;
 border-radius:9px;
 background:#191a20;
 cursor:pointer;
 list-style:none;
}
.account summary::-webkit-details-marker { display:none; }
.account summary:hover,.account[open] summary { border-color:#7789a2; background:#242833; }
.account-avatar { display:grid; place-items:center; width:1.65rem; aspect-ratio:1; flex:none; border-radius:5px; color:#d8e5f6; background:#303f54; font-size:.78rem; font-weight:700; }
.account-name { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; max-width:clamp(5rem,25vw,14rem); font-size:.85rem; }
.account-chevron { width:.4rem; height:.4rem; flex:none; margin:0 .14rem .2rem; border:solid #adadb5; border-width:0 1px 1px 0; transform:rotate(45deg); }
.account[open] .account-chevron { transform:rotate(225deg); margin-top:.35rem; }
.account-menu {
 max-height:calc(100dvh - 6rem);
 overflow:auto;
 position:absolute;
 right:0;
 top:calc(100% + .55rem);
 padding:.95rem;
 background:#16171c;
 border:1px solid #373944;
 border-radius:11px;
 width:min(21rem,calc(100vw - 3rem));
 box-shadow:0 .85rem 2.5rem #000a;
}
.account-menu .button { padding:.5rem .8rem; }
.app-footer {
 display:flex;
 align-items:center;
 justify-content:space-between;
 flex-wrap:wrap;
 gap:.65rem 1rem;
 padding:1rem .25rem .1rem;
 border-top:1px solid #303139;
 color:var(--muted);
 font-size:.8rem;
}
.footer-divider { margin:0 .35rem; color:#8095b0; }
.app-footer a { color:#d8e5f6; text-decoration:none; }
.app-footer a:hover { text-decoration:underline; }

</style>
