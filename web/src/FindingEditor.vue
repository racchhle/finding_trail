<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef } from "vue";
import {
  useAPI,
  body,
  errorMessage,
  type Asset,
  type Finding,
  type Member,
  type Page,
} from "./api";
const { projectId, finding, initialAsset, initialTitle, initialEndpoint } = defineProps<{
  projectId: string;
  finding?: Finding;
  initialAsset?: Asset;
  initialTitle?: string;
  initialEndpoint?: string;
}>();
const emit = defineEmits<{ saved: [id: string] }>();
const api = useAPI();
type Category = {
  id: string;
  name: string;
  priority: number | null;
  severity: string;
};
const assets = shallowRef<Asset[]>([]);
const members = shallowRef<Member[]>([]);
const categories = shallowRef<Category[]>([]);
const version = shallowRef("");
const moreAssets = shallowRef(false);
const moreMembers = shallowRef(false);
const busy = shallowRef(true);
const error = shallowRef("");
const form = reactive({
  assetId: finding?.assetId || initialAsset?.id || "",
  title: finding?.title || initialTitle || "",
  endpoint: finding?.endpoint || initialEndpoint || "",
  description: finding?.description || "",
  impact: finding?.impact || "",
  recommendation: finding?.recommendation || "",
  assignedTo: finding?.assignedTo || "",
  catalogId: finding?.catalogId || "",
  severity: finding?.severity || "medium",
  ratingReason: finding?.ratingReason || "",
});
const selectedCategory = computed(() =>
  categories.value.find((c) => c.id === form.catalogId),
);
const developers = computed(() =>
  members.value.filter((m) => m.role === "developer"),
);
async function loadAssets() {
  try {
    const page = await api.json<Page<Asset>>(
      `/projects/${projectId}/assets?limit=100&offset=${assets.value.length}`,
    );
    assets.value = [...assets.value, ...page.items];
    moreAssets.value = page.hasMore;
  } catch (e) {
    error.value = errorMessage(e);
  }
}
async function loadMembers() {
  try {
    const page = await api.json<Page<Member>>(
      `/projects/${projectId}/members?limit=100&offset=${members.value.length}`,
    );
    members.value = [...members.value, ...page.items];
    moreMembers.value = page.hasMore;
  } catch (e) {
    error.value = errorMessage(e);
  }
}
function suggestSeverity() {
  if (selectedCategory.value?.severity)
    form.severity = selectedCategory.value.severity;
}
async function save() {
  busy.value = true;
  error.value = "";
  try {
    const result = await api.json<{ id: string }>(
      `/projects/${projectId}/findings${finding ? "/" + finding.id : ""}`,
      { ...body(form), method: finding ? "PUT" : "POST" },
    );
    emit("saved", result.id);
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}
onMounted(async () => {
  try {
    const [, , catalog] = await Promise.all([
      loadAssets(),
      loadMembers(),
      api.json<{ items: Category[]; version: string }>("/catalog"),
    ]);
    categories.value = catalog.items;
    version.value = catalog.version;
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
});
</script>

<template>
  <form class="surface form-stack" @submit.prevent="save">
    <h2>{{ finding ? "Ubah draf temuan" : "Catat temuan manual" }}</h2>
    <p class="hint">
      Simpan sebagai draf, kemudian tambahkan bukti dan lakukan validasi.
    </p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <label
      >Judul temuan<input
        v-model="form.title"
        required
        maxlength="200"
        placeholder="SQL injection pada pencarian produk"
    /></label>
    <div class="form-grid">
      <label
        >Aset dalam scope<select v-model="form.assetId" required>
          <option disabled value="">Pilih aset</option>
          <option v-if="initialAsset && !assets.some(a => a.id === initialAsset?.id)" :value="initialAsset.id">{{ initialAsset.value }} — {{ initialAsset.environment }}</option>
          <option v-for="asset in assets" :key="asset.id" :value="asset.id">
            {{ asset.value }} — {{ asset.environment }}
          </option>
        </select></label
      ><label
        >Endpoint terdampak<input
          v-model="form.endpoint"
          maxlength="2000"
          placeholder="/api/products/search"
      /></label>
    </div>
    <button
      v-if="moreAssets"
      type="button"
      class="button secondary"
      @click="loadAssets"
    >
      Muat pilihan aset lainnya
    </button>
    <p v-if="!assets.length && !busy" class="hint">
      Tambahkan aset melalui tab Scope aset terlebih dahulu.
    </p>
    <label
      >Kondisi yang ditemukan<textarea
        v-model="form.description"
        maxlength="16000"
        placeholder="Jelaskan kondisi dan langkah reproduksi yang diamati."
      /></label
    ><label
      >Dampak yang teramati<textarea
        v-model="form.impact"
        maxlength="16000"
        placeholder="Catat dampak yang benar-benar diamati saat pengujian."
      /></label
    ><label
      >Rekomendasi perbaikan<textarea
        v-model="form.recommendation"
        maxlength="16000"
      />
    </label>
    <label
      >Kategori Bugcrowd VRT<select
        v-model="form.catalogId"
        @change="suggestSeverity"
      >
        <option value="">Rating manual / kategori belum didukung</option>
        <option
          v-for="category in categories"
          :key="category.id"
          :value="category.id"
        >
          {{ category.name
          }}{{
            category.priority
              ? " — P" + category.priority
              : " — bergantung konteks"
          }}
        </option>
      </select></label
    >
    <p class="hint">
      Snapshot VRT: {{ version.slice(0, 10) }}. Rating awal
      {{ selectedCategory?.severity || "ditentukan berdasarkan konteks" }}.
      P1–P5 dipetakan ke Critical–Info; severity akhir tetap ditentukan
      pentester.
      <a
        href="https://github.com/bugcrowd/vulnerability-rating-taxonomy"
        target="_blank"
        rel="noreferrer"
        >Lihat sumber VRT</a
      >.
    </p>
    <div class="form-grid">
      <label
        >Severity akhir<select v-model="form.severity">
          <option value="critical">Critical</option>
          <option value="high">High</option>
          <option value="medium">Medium</option>
          <option value="low">Low</option>
          <option value="info">Info</option>
        </select></label
      ><label
        >Developer penanggung jawab<select v-model="form.assignedTo">
          <option value="">Belum ditugaskan</option>
          <option
            v-for="member in developers"
            :key="member.subject"
            :value="member.subject"
          >
            {{ member.subject }}
          </option>
        </select></label
      >
    </div>
    <button
      v-if="moreMembers"
      type="button"
      class="button secondary"
      @click="loadMembers"
    >
      Muat anggota lainnya
    </button>
    <label
      >Alasan severity<textarea
        v-model="form.ratingReason"
        maxlength="4000"
        placeholder="Wajib untuk High/Critical, rating manual, atau rating yang berbeda dari katalog."
      />
    </label>
    <button class="button primary" :disabled="busy || !assets.length">
      {{ busy ? "Memproses..." : "Simpan draf" }}
    </button>
  </form>
</template>
