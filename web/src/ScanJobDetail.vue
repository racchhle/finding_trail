<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import { injectionResultLabel, scanLogTime, scanStatus, scanTime, type ScanDetail } from "./scanTypes";
import { scanIsActive } from "./scanPolling";
import type { Asset } from "./api";
const { detail, offset, busy } = defineProps<{
  detail: ScanDetail;
  offset: number;
  busy: boolean;
}>();
const emit = defineEmits<{
  cancel: [id: string];
  page: [offset: number];
  openFinding: [id: string];
  openMap: [asset: Asset];
}>();
const logElement = ref<HTMLOListElement | null>(null);
watch(
  () => {
    const latest = detail.events[detail.events.length - 1];
    return latest ? `${detail.events.length}:${latest.createdAt}:${latest.message}` : "empty";
  },
  async () => {
    await nextTick();
    if (logElement.value) logElement.value.scrollTop = logElement.value.scrollHeight;
  },
  { immediate: true, flush: "post" },
);
</script>

<template>
  <section class="surface scan-detail" aria-labelledby="scan-detail-title">
    <div class="section-heading">
      <div>
        <p class="eyebrow">DETAIL SCAN</p>
        <h3 id="scan-detail-title">
          {{ scanStatus[detail.job.status] || detail.job.status }}
        </h3>
      </div>
      <button
        v-if="scanIsActive(detail.job.status)"
        class="button secondary"
        :disabled="busy || detail.job.cancelRequested"
        @click="emit('cancel', detail.job.id)"
      >
        {{
          detail.job.cancelRequested ? "Menunggu pembatalan…" : "Batalkan scan"
        }}
      </button>
    </div>
    <p class="hint">
      {{ detail.job.scannerVersion }} · {{ detail.job.templateVersion }} ·
      {{ detail.job.trigger === "manual" ? "Manual" : "Terjadwal" }}
    </p>
    <p>
      {{ detail.job.requests }} request · {{ detail.job.resultCount }} hasil template ·
      <strong>{{ detail.uniqueSubdomainCount }} subdomain unik pada hasil</strong>
    </p>
    <p class="hint">
      Mulai: {{ scanTime(detail.job.startedAt) }}<br />Selesai:
      {{ scanTime(detail.job.finishedAt) }}
    </p>
    <p v-if="detail.job.reason" class="error" role="status">
      {{ detail.job.reason }}
    </p>
    <section class="scan-log-section" aria-labelledby="scan-log-title">
      <h4 id="scan-log-title">Live log</h4>
      <p v-if="!detail.events.length" class="muted">Belum ada log untuk scan ini.</p>
      <ol v-else ref="logElement" class="scan-log" role="log" aria-label="Log proses scan" aria-relevant="additions">
        <li v-for="(event, index) in detail.events" :key="event.createdAt + ':' + index">
          <time :datetime="event.createdAt">{{ scanLogTime(event.createdAt) }}</time>
          <span>{{ event.message }}</span>
        </li>
      </ol>
    </section>
    <section v-if="detail.job.profileId === 'web-safe-injection-v1'" class="injection-summary" aria-labelledby="injection-summary-title">
      <h4 id="injection-summary-title">Ringkasan XSS dan SQL injection</h4>
      <ul>
        <li><strong>Reflected XSS</strong><span>{{ injectionResultLabel(detail.job.status, detail.injectionSummary.xss) }}</span><small>Indikasi refleksi HTML, bukan bukti eksekusi JavaScript.</small></li>
        <li><strong>Eksekusi JavaScript</strong><span>{{ injectionResultLabel(detail.job.status, detail.injectionSummary.xssExecution) }}</span><small>Konfirmasi marker DOM melalui Chromium headless terisolasi.</small></li>
        <li><strong>SQL injection boolean</strong><span>{{ injectionResultLabel(detail.job.status, detail.injectionSummary.sqlInjection) }}</span><small>Perbandingan respons tanpa pengambilan atau penyimpanan isi database.</small></li>
      </ul>
    </section>
    <section v-if="detail.job.inventoryNote"><h4>Pembaruan inventaris</h4><p style="white-space: pre-line">{{ detail.job.inventoryNote }}</p></section>
    <ul class="target-list">
      <li
        v-for="target in detail.job.targets"
        :key="target.url + target.asset.id"
      >
        <code>{{ target.url }}</code>
        <span class="muted">· {{ target.asset.environment }}</span>
        <button type="button" class="button secondary" @click="emit('openMap', target.asset)">
          Lihat Asset Map
        </button>
      </li>
    </ul>
    <p class="hint">
      Hasil otomatis perlu ditinjau. Temuan yang tidak muncul kembali tidak
      otomatis ditutup.
    </p>
    <p v-if="!detail.items.length && detail.job.profileId !== 'web-safe-injection-v1'" class="muted">
      {{
        scanIsActive(detail.job.status)
          ? "Hasil akan muncul saat pemeriksaan menemukan kecocokan."
          : "Belum ada hasil pada halaman ini. Tidak ada hasil bukan jaminan bebas kerentanan."
      }}
    </p>
    <ul v-else class="result-list">
      <li v-for="result in detail.items" :key="result.id">
        <button
          class="result-link"
          @click="emit('openFinding', result.findingId)"
        >
          <span class="badge" :class="result.severity">{{
            result.severity
          }}</span
          ><span
            ><strong>{{ result.title }}</strong
            ><small>{{ result.endpoint }}</small
            ><small
              >{{
                result.created ? "Draf baru" : "Mengacu pada temuan sebelumnya"
              }}
              · {{ result.templateId }}</small
            ></span
          >
        </button>
      </li>
    </ul>
    <div v-if="offset || detail.hasMore" class="actions">
      <button
        class="button secondary"
        :disabled="busy || offset === 0"
        @click="emit('page', Math.max(0, offset - 50))"
      >
        Hasil sebelumnya</button
      ><button
        class="button secondary"
        :disabled="busy || !detail.hasMore"
        @click="emit('page', offset + 50)"
      >
        Hasil berikutnya
      </button>
    </div>
  </section>
</template>

<style scoped>
.scan-detail {
  margin-top: 24px;
}
.scan-log-section{margin:20px 0}.scan-log-section h4{margin-bottom:8px}.scan-log{list-style:none;margin:0;padding:12px 16px;max-height:320px;overflow:auto;border:1px solid var(--border);border-radius:8px;background:var(--panel);font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:.875rem;font-variant-numeric:tabular-nums}.scan-log li{display:flex;gap:12px;padding:4px 0}.scan-log time{flex-shrink:0;color:var(--muted)}.scan-log span{min-width:0;overflow-wrap:anywhere}@media(max-width:600px){.scan-log li{flex-direction:column;gap:2px}}
.injection-summary ul{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;list-style:none;padding:0}.injection-summary li{padding:16px;border:1px solid var(--border);border-radius:8px}.injection-summary span,.injection-summary small{display:block;margin-top:6px}.injection-summary small{color:var(--muted)}
@media(max-width:600px){.injection-summary ul{grid-template-columns:1fr}}
.target-list {
  padding-left: 20px;
  overflow-wrap: anywhere;
}
.result-list {
  list-style: none;
  padding: 0;
}
.result-list li {
  border-top: 1px solid var(--border);
}
.result-link {
  display: flex;
  text-align: left;
  gap: 16px;
  width: 100%;
  padding: 16px 0;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font: inherit;
}
.result-link small {
  display: block;
  overflow-wrap: anywhere;
  color: var(--muted);
  margin-top: 4px;
}
.result-link > span:last-child {
  min-width: 0;
}
.actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
</style>
