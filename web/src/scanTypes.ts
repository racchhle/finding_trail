import type { Asset } from './api'
export type ScanTarget = { asset: Asset; url: string; parameters?: string[] }
export type ScanJob = {
 id: string; projectId: string; scheduleId: string | null; targets: ScanTarget[]; profileId: string
 trigger: 'manual' | 'schedule'; status: string; cancelRequested: boolean; reason: string
 requests: number; resultCount: number; scannerVersion: string; templateVersion: string; inventoryNote: string
 createdAt: string; startedAt: string | null; finishedAt: string | null; heartbeatAt: string | null
}
export type ScanResult = { id: string; findingId: string; assetId: string; title: string; severity: string; endpoint: string; templateId: string; created: boolean; observedAt: string }
export type ScanEvent = { message: string; createdAt: string }
export type ScanDetail = { job: ScanJob; items: ScanResult[]; hasMore: boolean; uniqueSubdomainCount: number; injectionSummary: { xss: number; xssExecution: number; sqlInjection: number }; events: ScanEvent[] }
export type ScanSchedule = { id: string; targets: ScanTarget[]; profileId: string; frequency: 'daily' | 'weekly'; clock: string; weekday: number; enabled: boolean; nextRunAt: string; reason: string; version: number }
export const scanStatus: Record<string, string> = { queued: 'Antre', running: 'Berjalan', completed: 'Selesai', failed: 'Gagal', cancelled: 'Dibatalkan', incomplete: 'Tidak lengkap' }
export const scanDays = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']
export function scanTime(value: string | null) { return value ? new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Jakarta' }).format(new Date(value)) + ' WIB' : '—' }
export function scanLogTime(value: string) { return new Intl.DateTimeFormat('id-ID', { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false, timeZone: 'Asia/Jakarta' }).format(new Date(value)) + ' WIB' }
export function injectionResultLabel(status: string, count: number) {
 if (status === 'queued' || status === 'running') return 'Sedang diperiksa'
 if (status !== 'completed') return 'Belum dapat disimpulkan'
 return count > 0 ? `${count} indikasi · tinjau hasil di bawah` : 'Tidak ada indikasi'
}
