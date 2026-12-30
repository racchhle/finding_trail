import { inject, type InjectionKey } from 'vue'
import type { FindingTriage } from './findingTriage'
export type Identity = { subject: string; issuer: string; username: string }
export type Page<T> = { items: T[]; hasMore: boolean }
export type Project = { id: string; name: string; description: string; role: 'pentester' | 'developer' }
export type Asset = { id: string; kind: string; value: string; environment: string; ports: string; path: string }
export type Member = { subject: string; role: 'pentester' | 'developer' }
export type Finding = { id: string; assetId: string; title: string; endpoint: string; description: string; impact: string; recommendation: string; assignedTo: string; catalogId: string; catalogSeverity: string; catalogVersion: string; severity: string; ratingReason: string; status: string; sourceSeverity: string | null; source: string; templateId: string; sourceEndpoint: string; workflowVersion: number; retestCriteria: string; activeRetestId: string; closedAt: string | null; triage: FindingTriage | null; followUpDueAt: string | null; followUpOverdue: boolean }
export type API = { json<T>(path: string, options?: RequestInit): Promise<T>; blob(path: string, options?: RequestInit): Promise<Blob> }
export const apiKey: InjectionKey<API> = Symbol('findingtrail-api')
export function useAPI() { const api = inject(apiKey); if (!api) throw new Error('API context missing'); return api }
export function body(value: unknown): RequestInit { return { method: 'POST', body: JSON.stringify(value) } }
export function errorMessage(error: unknown) { return error instanceof Error ? error.message : 'Operasi gagal. Coba kembali.' }
export const statusLabels: Record<string, string> = { draft: 'Draft', confirmed: 'Terkonfirmasi', in_progress: 'Dalam Perbaikan', ready_for_retest: 'Siap Retest', closed: 'Ditutup', false_positive: 'False positive' }