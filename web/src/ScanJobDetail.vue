<script setup lang="ts">
import { scanStatus, scanTime, type ScanDetail } from "./scanTypes";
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
    <p v-if="!detail.items.length" class="muted">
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
