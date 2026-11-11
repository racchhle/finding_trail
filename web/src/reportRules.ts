export type ReportEvidence = { id: string; title: string; kind: string; mime: string; createdAt: string }
export function reportSelectionError(findings: string[], evidence: string[], owners: Record<string, string>): string {
 if (findings.length > 50 || evidence.length > 50) return 'Pilih maksimal 50 temuan dan 50 bukti per laporan.'
 if (new Set(findings).size !== findings.length || new Set(evidence).size !== evidence.length) return 'Pilihan laporan tidak boleh berulang.'
 if (evidence.some(id => !owners[id] || !findings.includes(owners[id]!))) return 'Bukti harus berasal dari temuan yang dipilih.'
 return ''
}
