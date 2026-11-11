<script setup lang="ts">
import AuthPanel from './AuthPanel.vue'
</script>

<template>
 <div class="shell">
  <header class="header"><a class="brand" href="/" aria-label="FindingTrail beranda"><span class="mark" aria-hidden="true">F/</span> FindingTrail</a><span class="phase">M1 / FONDASI</span></header>
  <main class="main">
   <section class="intro" aria-labelledby="title">
    <p class="eyebrow">WORKSPACE PENTEST WEB &amp; API</p>
    <h1 id="title">Setiap temuan,<br />jelas jejaknya.</h1>
    <p class="lead">Dari bukti awal hingga retest terakhir. Satu tempat untuk mencatat, meninjau, dan menuntaskan temuan keamanan.</p>
    <ol class="trail" aria-label="Alur penanganan temuan"><li>Temukan</li><li>Validasi</li><li>Perbaiki</li><li>Retest</li></ol>
   </section>
   <AuthPanel />
  </main>
  <footer class="footer"><span>FindingTrail / Workspace Pentest</span><span>Fondasi autentikasi · Pengembangan lokal</span></footer>
 </div>
</template>

<style scoped>
.shell { max-width:1200px; margin:auto; padding:32px clamp(20px,5vw,64px); min-height:100dvh; display:flex; flex-direction:column; }
.header,.footer { display:flex; justify-content:space-between; gap:20px; align-items:center; }
.brand { display:flex; gap:12px; align-items:center; font-size:1.2rem; font-weight:750; color:inherit; text-decoration:none; }
.mark { display:grid; place-items:center; width:38px; height:38px; background:#184b38; color:#fff; border-radius:9px; font-size:1rem; }
.phase { font-size:.7rem; letter-spacing:.12em; color:#56645e; }
.main { flex:1; display:grid; grid-template-columns:1.1fr 1fr; gap:clamp(32px,6vw,90px); align-items:center; padding:70px 0; }
h1 { font-size:clamp(2.6rem,5vw,4.4rem); line-height:1.08; letter-spacing:-.055em; font-weight:650; margin:24px 0; }
.lead { max-width:440px; color:#56645e; font-size:1.05rem; line-height:1.8; }
.trail { display:flex; flex-wrap:wrap; gap:16px; list-style:none; padding:24px 0 0; font-size:.78rem; color:#466052; counter-reset:step; }
.trail li { counter-increment:step; }
.trail li::before { content:'0' counter(step); color:#8d5b32; margin-right:7px; }
.footer { color:#64716a; font-size:.73rem; border-top:1px solid #d9e3de; padding-top:22px; flex-wrap:wrap; }
@media(max-width:760px) { .main { grid-template-columns:1fr; padding:48px 0; } .phase { font-size:.6rem; } }
</style>