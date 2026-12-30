<script setup lang="ts">
import { computed, reactive, shallowRef } from "vue";
import { useAPI, body, errorMessage } from "./api";
import {
  buildImportSelections,
  canSelectImport,
  importSeverities,
  type ImportChoice,
  type ImportResult,
  type NucleiItem,
} from "./importRules";

const { projectId } = defineProps<{ projectId: string }>();
const emit = defineEmits<{ openFinding: [id: string] }>();
const api = useAPI();
const formats = { nuclei: ".jsonl", zap: ".json", dalfox: ".jsonl,.json", sqlmap: ".csv", garak: ".jsonl" };
const source = shallowRef<keyof typeof formats>("nuclei");
const endpoint = shallowRef("");
const file = shallowRef<File | null>(null);
const content = shallowRef("");
const reportInput = computed(() => ({
  content: content.value,
  source: source.value,
  ...(source.value === "garak" ? { endpoint: endpoint.value } : {}),
}));
const rows = shallowRef<NucleiItem[]>([]);
const choices = reactive<Record<number, ImportChoice>>({});
const selected = shallowRef<number[]>([]);
const busy = shallowRef(false);
const error = shallowRef("");
const reviewed = shallowRef(false);
const result = shallowRef<ImportResult | null>(null);
const page = shallowRef(0);
const pageSize = 50;
const pageCount = computed(() =>
  Math.max(1, Math.ceil(rows.value.length / pageSize)),
);
const visibleRows = computed(() =>
  rows.value.slice(page.value * pageSize, (page.value + 1) * pageSize),
);
const summary = computed(() => ({
  errors: rows.value.filter((row) => row.error).length,
  unmatched: rows.value.filter((row) => !row.error && !row.candidates.length)
    .length,
  ambiguous: rows.value.filter((row) => !row.error && row.candidates.length > 1)
    .length,
  duplicates: rows.value.filter(
    (row) => row.existingFindingId || row.duplicateOfLine,
  ).length,
}));
function resetReview() {
  reviewed.value = false;
}
function chooseFile(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0] || null;
  clearPreview();
}
function clearPreview() {
  refreshMessage.value="";
  content.value = "";
  rows.value = [];
  selected.value = [];
  result.value = null;
  error.value = "";
  page.value = 0;
  resetReview();
  for (const key of Object.keys(choices)) delete choices[Number(key)];
}
function locked(row: NucleiItem) {
  return Boolean(
    row.error ||
    row.existingFindingId ||
    row.duplicateOfLine ||
    !row.candidates.length,
  );
}
function eligible(row: NucleiItem) {
  return canSelectImport(row, choices[row.line]);
}
function changedChoice(row: NucleiItem) {
  selected.value = selected.value.filter((line) => line !== row.line);
  resetReview();
}
function toggle(row: NucleiItem) {
  if (selected.value.includes(row.line))
    selected.value = selected.value.filter((line) => line !== row.line);
  else if (eligible(row) && selected.value.length < 100)
    selected.value = [...selected.value, row.line];
  resetReview();
}
function selectPage() {
  const next = new Set(selected.value);
  for (const row of visibleRows.value) {
    if (next.size >= 100) break;
    if (eligible(row)) next.add(row.line);
  }
  selected.value = [...next];
  resetReview();
}
async function preview() {
  if (!file.value) return;
  busy.value = true;
  error.value = "";
  result.value = null;
  rows.value = [];
  selected.value = [];
  page.value = 0;
  resetReview();
  try {
    if (!formats[source.value].split(",").some(ext => file.value!.name.toLowerCase().endsWith(ext)))
      throw new Error("Ekstensi file harus sesuai format laporan yang dipilih.");
    if (file.value.size > 2 * 1024 * 1024)
      throw new Error(
        "File maksimal 2 MiB. Pisahkan laporan yang lebih besar.",
      );
    content.value = new TextDecoder("utf-8", {
      fatal: true,
      ignoreBOM: true,
    }).decode(await file.value.arrayBuffer());
    const response = await api.json<{ fileHash: string; items: NucleiItem[] }>(
      `/projects/${projectId}/imports/preview`,
      body(reportInput.value),
    );
    rows.value = response.items;
    for (const key of Object.keys(choices)) delete choices[Number(key)];
    for (const row of response.items)
      choices[row.line] = {
        assetId: row.candidates.length === 1 ? row.candidates[0]!.id : "",
        severity: row.severity,
      };
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}
const refreshMessage = shallowRef("");
async function refreshSource(row:NucleiItem) {
  busy.value=true; error.value=""; refreshMessage.value="";
  try {
    await api.json(`/projects/${projectId}/imports`,body({...reportInput.value,reviewed:true,refreshSource:true,
      selections:[{line:row.line,assetId:row.existingAssetId}]}));
    refreshMessage.value="Rating sumber diperbarui untuk "+row.title;
  } catch(e){error.value=errorMessage(e)} finally{busy.value=false}
}
async function save() {
  busy.value = true;
  error.value = "";
  try {
    if (!reviewed.value)
      throw new Error("Tinjau dan konfirmasi hasil sebelum menyimpan.");
    const selections = buildImportSelections(
      rows.value,
      selected.value,
      choices,
    );
    const response = await api.json<ImportResult>(
      `/projects/${projectId}/imports`,
      body({ ...reportInput.value, selections, reviewed: true }),
    );
    result.value = response;
    const imported = new Map(
      response.items.map((item) => [
        rows.value.find((row) => row.line === item.line)!.fingerprint,
        item.findingId,
      ]),
    );
    rows.value = rows.value.map((row) => ({
      ...row,
      existingFindingId: imported.get(row.fingerprint) || row.existingFindingId,
    }));
    selected.value = [];
    resetReview();
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section class="surface form-stack">
    <div>
      <h2>Impor hasil pemeriksaan</h2>
      <p class="muted">
        Unggah laporan dari pengujian yang sudah dijalankan. Pilih hasil
        yang akan dicatat sebagai draf untuk ditinjau pentester.
      </p>
    </div>
    <label>Sumber dan format<select v-model="source" :disabled="busy" @change="file=null; clearPreview()">
      <option value="nuclei">Nuclei JSONL</option><option value="zap">ZAP Traditional JSON (laporan pasif)</option>
      <option value="dalfox">Dalfox JSONL / JSON dengan findings</option><option value="sqlmap">SQLMap CSV multi-target</option>
      <option value="garak">Garak report JSONL</option>
    </select></label>
    <label v-if="source === 'garak'">URL endpoint LLM yang diuji
      <input v-model.trim="endpoint" type="url" maxlength="2000" :disabled="busy" @input="clearPreview" />
    </label>
    <label
      >File laporan<input :key="source"
        type="file"
        :accept="formats[source]"
        :disabled="busy"
        @change="chooseFile"
    /></label>
    <p class="hint">
      Maksimal 2 MiB dan 1000 hasil. FindingTrail membaca
      laporan ini tanpa menjalankan pemindaian atau menghubungi target.
    </p>
    <button class="button primary" :disabled="busy || !file || (source === 'garak' && !endpoint)" @click="preview">
      {{ busy ? "Memproses..." : "Buat pratinjau" }}
    </button>
    <p v-if="refreshMessage" role="status">{{refreshMessage}}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-else-if="content && !busy && !rows.length" role="status">Laporan tidak memuat hasil yang dapat ditinjau.</p>
    <p class="hint">
      Request/response mentah dan extracted results tidak otomatis dijadikan
      bukti. Tambahkan bukti melalui langkah peninjauan pada draf temuan. Rating
      sumber tetap disimpan terpisah dari severity akhir.
    </p>
  </section>
  <section v-if="result" class="surface" role="status">
    <h2>Hasil penyimpanan</h2>
    <p>
      {{ result.created }} draf dibuat · {{ result.skipped }} hasil sudah pernah
      diimpor dan dilewati.
    </p>
    <ul class="result-list">
      <li v-for="item in result.items" :key="item.line">
        <span
          >Baris {{ item.line }} ·
          {{ item.created ? "Draf baru" : "Temuan yang sudah ada" }}</span
        ><button class="back-link" @click="emit('openFinding', item.findingId)">
          Buka temuan →
        </button>
      </li>
    </ul>
  </section>
  <section v-if="rows.length" class="surface form-stack">
    <div class="section-heading">
      <div>
        <h2>Pratinjau {{ rows.length }} hasil</h2>
        <p class="hint">
          {{ summary.unmatched }} di luar scope · {{ summary.ambiguous }} perlu
          pilihan aset · {{ summary.duplicates }} duplikat ·
          {{ summary.errors }} baris bermasalah
        </p>
      </div>
      <span class="badge">{{ selected.length }} / 100 dipilih</span>
    </div>
    <p v-if="summary.unmatched" class="hint">
      Hasil di luar scope tetap ditampilkan. Lengkapi Scope aset lalu buat ulang
      pratinjau untuk mencocokkannya. Domain cocok secara persis; subdomain
      harus terdaftar sendiri.
    </p>
    <div class="actions">
      <button
        class="button secondary"
        :disabled="busy || selected.length >= 100"
        @click="selectPage"
      >
        Pilih hasil layak di halaman ini</button
      ><button
        class="button secondary"
        :disabled="busy || !selected.length"
        @click="
          selected = [];
          resetReview();
        "
      >
        Hapus pilihan
      </button>
    </div>
    <ol class="preview-list">
      <li v-for="row in visibleRows" :key="row.line" class="preview-row">
        <div class="row-heading">
          <label class="checkbox"
            ><input
              type="checkbox"
              :aria-label="'Pilih hasil baris ' + row.line"
              :checked="selected.includes(row.line)"
              :disabled="
                busy ||
                !eligible(row) ||
                (!selected.includes(row.line) && selected.length >= 100)
              "
              @change="toggle(row)"
            /><span
              >Baris {{ row.line }} ·
              {{ row.title || "Hasil tidak valid" }}</span
            ></label
          ><span class="badge">{{
            row.sourceSeverity || "Periksa baris"
          }}</span>
        </div>
        <p v-if="row.error" class="error">{{ row.error }}</p>
        <template v-else>
          <code class="target">{{ row.endpoint }}</code>
          <p class="hint">{{ source }} · {{ row.templateId }}</p>
          <p v-if="row.confidence">Confidence sumber · {{row.confidence}}</p>
          <button v-if="source !== 'garak' && row.existingFindingId && row.candidates.some(a=>a.id===row.existingAssetId)" type="button" class="button secondary" :disabled="busy" @click="refreshSource(row)">Perbarui rating sumber</button>
          <p v-if="row.description">{{ row.description }}</p>
          <p v-if="row.existingFindingId" class="hint">
            Sudah pernah diimpor.
            <button
              class="back-link inline-link"
              @click="emit('openFinding', row.existingFindingId)"
            >
              Buka temuan yang ada
            </button>
          </p>
          <p v-else-if="row.duplicateOfLine" class="hint">
            Hasil yang sama dengan baris {{ row.duplicateOfLine }} dalam file
            ini.
          </p>
          <p v-if="!row.candidates.length" class="scope-warning">
            Belum cocok dengan aset dalam scope. Hasil ini belum dapat dipilih.
          </p>
          <template v-if="choices[row.line]">
            <div class="form-grid">
              <label
                >Aset dan environment<select
                  v-model="choices[row.line]!.assetId"
                  :disabled="busy || locked(row)"
                  @change="changedChoice(row)"
                >
                  <option value="">
                    {{
                      row.candidates.length
                        ? "Pilih aset yang sesuai"
                        : "Tidak ada aset yang cocok"
                    }}
                  </option>
                  <option
                    v-for="asset in row.candidates"
                    :key="asset.id"
                    :value="asset.id"
                  >
                    {{ asset.value }} · {{ asset.environment }} ·
                    {{ asset.kind }}
                  </option>
                </select></label
              ><label
                >Severity awal draf<select
                  v-model="choices[row.line]!.severity"
                  :disabled="busy || locked(row)"
                  @change="changedChoice(row)"
                >
                  <option value="">
                    Tentukan severity setelah meninjau konteks
                  </option>
                  <option
                    v-for="rating in importSeverities"
                    :key="rating"
                    :value="rating"
                  >
                    {{ rating }}
                  </option>
                </select></label
              >
            </div>
          </template>
          <p
            v-if="row.candidates.length > 1 && !row.existingFindingId"
            class="hint"
          >
            Beberapa aset cocok. Pilih aset/environment secara eksplisit sebelum
            memilih baris ini.
          </p>
          <details v-if="row.description || row.recommendation">
            <summary>Tinjau deskripsi dan rekomendasi sumber</summary>
            <p class="content-text">{{ row.description }}</p>
            <p v-if="row.recommendation" class="content-text">
              <strong>Rekomendasi sumber:</strong><br />{{ row.recommendation }}
            </p>
          </details>
        </template>
      </li>
    </ol>
    <div class="actions pagination">
      <button
        class="button secondary"
        :disabled="busy || page === 0"
        @click="page--"
      >
        Sebelumnya</button
      ><span>Halaman {{ page + 1 }} / {{ pageCount }}</span
      ><button
        class="button secondary"
        :disabled="busy || page + 1 >= pageCount"
        @click="page++"
      >
        Berikutnya
      </button>
    </div>
    <label class="checkbox"
      ><input
        v-model="reviewed"
        type="checkbox"
        :disabled="busy || !selected.length"
      />Saya sudah meninjau target, aset, metadata, dan severity hasil yang
      dipilih. Hasil ini akan disimpan sebagai draf yang belum
      tervalidasi.</label
    >
    <button
      class="button primary"
      :disabled="busy || !selected.length || !reviewed"
      @click="save"
    >
      Simpan {{ selected.length }} hasil sebagai draf
    </button>
  </section>
</template>

<style scoped>
.preview-list,
.result-list {
  list-style: none;
  padding: 0;
  margin: 0;
}
.preview-row {
  padding: 24px 0;
  border-bottom: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.preview-row:last-child {
  border-bottom: 0;
}
.row-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.row-heading label {
  font-size: 0.95rem;
}
.target {
  display: block;
  overflow-wrap: anywhere;
  font-size: 0.82rem;
  line-height: 1.7;
}
.scope-warning {
  background: #3b3020;
  color: #f1cd8a;
  border-radius: 7px;
  padding: 12px;
  font-size: 0.85rem;
  margin: 0;
}
.preview-row p {
  margin: 0;
}
.preview-row details {
  font-size: 0.84rem;
  line-height: 1.7;
}
.preview-row summary {
  cursor: pointer;
  color: var(--action);
}
.inline-link {
  display: inline;
  margin: 0;
  font-size: inherit;
}
.pagination {
  align-items: center;
}
.result-list li {
  display: flex;
  gap: 20px;
  align-items: center;
  justify-content: space-between;
  padding: 10px 0;
}
.result-list .back-link {
  margin: 0;
}
.section-heading {
  margin: 0;
}
@media (max-width: 600px) {
  .row-heading {
    flex-direction: column;
  }
  .result-list li {
    align-items: flex-start;
    flex-direction: column;
    gap: 8px;
  }
}
</style>
