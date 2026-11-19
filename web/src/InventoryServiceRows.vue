<script setup lang="ts">
import { computed } from 'vue'
import type { Asset } from './api'
import { scanTime } from './scanTypes'

export type Service = { port: number; ips: string[]; observedAt?: string; status?: number; asn?: string; provider?: string; title?: string; thumbnail?: string; technologies?: string[]; issuer?: string; certificateName?: string; expiresAt?: string }
export type AssetRecord = { value: string; environment: string; sources: string[]; asset: Asset | null; parent: Asset | null; firstSeen: string | null; lastSeen: string | null; scanStatus: string | null; scanId: string | null; hasResults: boolean; services: Service[]; dnsIPs: string[]; network: {origin: string; ip: string; observedAt: string; details: Partial<Service> | null}[] }
const props = defineProps<{ row: AssetRecord; inspection: string }>()
const emit = defineEmits<{ select: [] }>()
const host = computed(() => {
  if (props.row.asset?.kind === 'api') {
    try { return new URL(props.row.value).hostname } catch { return props.row.value }
  }
  return props.row.value
})
const services = computed(() => {
  const byPort = new Map<number,Service>()
  for (const service of props.row.services) byPort.set(service.port,{ ...service, ips: [...service.ips] })
  for (const item of props.row.network) {
    if (!item.origin) continue
    const url = new URL(item.origin)
    const port = Number(url.port || (url.protocol === 'https:' ? 443 : 80))
    let service = byPort.get(port)
    if (!service) {
      service = { ...item.details, port, ips: [], observedAt: item.observedAt }
      byPort.set(port,service)
    } else if (item.observedAt > (service.observedAt ?? '')) {
      Object.assign(service,item.details,{observedAt:item.observedAt})
    }
    if (!service.ips.includes(item.ip)) service.ips.push(item.ip)
  }
  return byPort.size ? [...byPort.values()].sort((a,b)=>a.port-b.port) : [{port:0,ips:[...new Set([...props.row.dnsIPs,...props.row.network.map(n=>n.ip)])]} as Service]
})
function expiry(value:string) { return new Date(value).getTime() < Date.now() ? 'Kedaluwarsa' : 'Berlaku hingga' }
</script>
<template>
  <article v-for="s in services" :key="s.port" class="service-row">
    <div class="identity">
      <button class="address" @click="emit('select')">{{ s.port && host.includes(':') && !host.startsWith('[') ? '[' + host + ']' : host }}<span v-if="s.port">:{{ s.port }}</span></button>
      <div class="chips">
        <b v-if="s.status" class="chip" :class="s.status < 400 ? 'ok' : 'bad'">HTTP {{ s.status }}</b>
        <span v-if="s.asn" class="chip">{{ s.asn }}</span>
        <span v-for="ip in s.ips" :key="ip" class="chip">{{ ip }}</span>
      </div>
      <small>{{ row.environment }} · {{ row.asset ? 'Dalam scope' : 'Ditemukan' }}</small>
      <small v-if="row.asset?.kind === 'api'">{{ row.value }}</small>
      <small v-if="!s.port && row.asset?.ports">Port scope · {{ row.asset.ports }}</small>
    </div>
    <div class="preview"><img v-if="s.thumbnail" :src="s.thumbnail" alt="Pratinjau layanan" loading="lazy"><div v-else class="placeholder">Tanpa pratinjau</div><small v-if="s.title">{{ s.title }}</small></div>
    <div><small>Teknologi / penyedia</small><div class="chips"><span v-if="s.provider" class="chip">{{ s.provider }}</span><span v-for="tech in s.technologies" :key="tech" class="chip">{{ tech }}</span><span v-if="!s.provider && !s.technologies?.length">—</span></div></div>
    <div><small>Sertifikat TLS</small><span v-if="s.expiresAt" class="chip" :class="expiry(s.expiresAt)==='Kedaluwarsa' ? 'bad' : ''">{{ expiry(s.expiresAt) }} · {{ scanTime(s.expiresAt) }}</span><small v-if="s.issuer">{{ s.issuer }}</small><small v-if="s.certificateName">{{ s.certificateName }}</small><span v-if="!s.expiresAt && !s.issuer && !s.certificateName">—</span></div>
    <div><small>Terakhir tercatat</small><span>{{ scanTime(s.observedAt || row.lastSeen) }}</span><small>{{ row.sources.join(' · ') }}</small><small>{{ inspection }}</small></div>
  </article>
</template>
<style scoped>
.service-row{display:grid;grid-template-columns:minmax(12rem,1.7fr) minmax(6rem,.8fr) 1fr 1.1fr 1fr;align-items:center;gap:1rem;padding:1rem .25rem;border-bottom:1px solid var(--border);font-size:.82rem;overflow-wrap:anywhere}
.service-row>div{min-width:0}.address{background:none;border:none;padding:0;color:inherit;font:600 .9rem ui-monospace,monospace;cursor:pointer;text-align:left}.address:hover{text-decoration:underline}.address span,small{color:var(--muted)}small{display:block;margin:.3rem 0;font-size:.76rem}
.chips{display:flex;gap:.3rem;flex-wrap:wrap;margin:.4rem 0}.chip{display:inline-block;padding:.15rem .36rem;border:1px solid var(--border);border-radius:4px;font:.73rem ui-monospace,monospace}.ok{color:#8be4b7}.bad{color:#ffb4ac}.preview img,.placeholder{width:100%;max-width:8rem;aspect-ratio:16/10;object-fit:contain;border-radius:6px;background:var(--panel);border:1px solid var(--border)}.placeholder{display:grid;place-content:center;border-style:dashed;color:var(--muted);font-size:.69rem}
@media(max-width:1050px){.service-row{grid-template-columns:2fr 1fr 1fr}.identity{grid-column:span 2}}@media(max-width:620px){.service-row{grid-template-columns:1fr 1fr}.identity{grid-column:1/-1}}
</style>
