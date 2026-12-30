<script setup lang="ts">
import TlsAudit from './TlsAudit.vue'
import { computed, ref } from 'vue'
import { body, errorMessage, useAPI, type Asset } from './api'
import type { AssetRecord } from './InventoryServiceRows.vue'
import { scanTime } from './scanTypes'
const props = defineProps<{ projectId: string; asset: Asset; network: AssetRecord['network'] }>()
const emit = defineEmits<{ saved: [message: string] }>()
const api = useAPI()
const ports = computed(() => {
  if (props.asset.kind === 'api') {
    const url = new URL(props.asset.value)
    return [Number(url.port || (url.protocol === 'https:' ? 443 : 80))]
  }
  return [...new Set((props.asset.ports || '443').split(',').map(Number))]
})
const port = ref(ports.value[0])
const saved = computed(() => [...props.network].sort((a,b) => Date.parse(b.observedAt) - Date.parse(a.observedAt)).find(obs => {
  if (!obs.details?.status || !obs.origin) return false
  const url = new URL(obs.origin)
  return Number(url.port || (url.protocol === 'https:' ? 443 : 80)) === port.value
}))
const domain = computed(() => ['domain', 'subdomain'].includes(props.asset.kind))
const busy = ref(false), error = ref(''), dnsResult = ref('')
async function inspect() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  dnsResult.value = ''
  try {
    if (domain.value) {
      try {
        const dns = await api.json<{ips: string[]}>(`/projects/${props.projectId}/inventory/resolve`,
          body({ hostname: props.asset.value, environment: props.asset.environment }))
        dnsResult.value = 'DNS · ' + dns.ips.join(', ')
        emit('saved', dnsResult.value)
      } catch (e) {
        dnsResult.value = 'DNS · ' + errorMessage(e)
      }
    }
    const result = await api.json<{url:string;status:number}>(`/projects/${props.projectId}/assets/${props.asset.id}/httpx`,body({port:port.value}))
    emit('saved', `${result.url} · HTTP ${result.status}. Observasi httpx tersimpan.`)
  } catch (e) { error.value = errorMessage(e) }
  finally { busy.value = false }
}
</script>
<template>
  <form class="actions" @submit.prevent="inspect">
    <label>Port layanan<select v-model="port" :disabled="busy"><option v-for="p in ports" :key="p" :value="p">{{ p }}</option></select></label>
    <div v-if="saved?.details" class="form-stack">
      <strong>{{ saved.origin }} · HTTP {{ saved.details.status }}</strong>
      <span v-if="saved.details.redirectTo">Tujuan pengalihan · {{ saved.details.redirectTo }}</span>
      <span v-if="saved.details.title">{{ saved.details.title }}</span>
      <span>IP {{ saved.ip }} · {{ scanTime(saved.observedAt) }}</span>
      <span v-if="saved.details.technologies?.length">{{ saved.details.technologies.join(' · ') }}</span>
      <span v-if="saved.details.issuer">TLS · {{ saved.details.issuer }}<template v-if="saved.details.expiresAt"> · {{ scanTime(saved.details.expiresAt) }}</template></span>
    </div>
    <button class="button secondary" :disabled="busy">{{ busy ? 'Memeriksa layanan…' : domain ? 'Verifikasi DNS & web' : 'Periksa dengan httpx' }}</button>
    <p v-if="dnsResult" role="status">{{ dnsResult }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </form>
  <TlsAudit v-if="saved?.origin.startsWith('https://') && saved.details" :details="saved.details" :observed-at="saved.observedAt" />
</template>
