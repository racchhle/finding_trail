import type { Asset } from './api'

export type NucleiItem = {
 line: number; templateId: string; title: string; endpoint: string
 sourceSeverity: string; severity: string; description: string; recommendation: string
 confidence?:string; existingAssetId?:string; fingerprint: string; error: string; duplicateOfLine: number
 candidates: Asset[]; existingFindingId: string
}
export type ImportChoice = { assetId: string; severity: string }
export type ImportSelection = ImportChoice & { line: number }
export type ImportResult = { created: number; skipped: number; items: { line: number; findingId: string; created: boolean }[] }
export const importSeverities = ['critical', 'high', 'medium', 'low', 'info']

export function canSelectImport(row: NucleiItem, choice?: ImportChoice): boolean {
 return Boolean(!row.error && !row.duplicateOfLine && !row.existingFindingId && choice &&
  importSeverities.includes(choice.severity) && row.candidates.some(asset => asset.id === choice.assetId))
}
export function buildImportSelections(rows: NucleiItem[], lines: number[], choices: Record<number, ImportChoice>): ImportSelection[] {
 if (!lines.length || lines.length > 100 || new Set(lines).size !== lines.length) throw new Error('Pilih 1 sampai 100 hasil yang berbeda.')
 const byLine = new Map(rows.map(row => [row.line, row]))
 return lines.map(line => {
  const row = byLine.get(line)
  const choice = choices[line]
  if (!row || !choice || !canSelectImport(row, choice)) throw new Error(`Periksa kembali aset dan severity baris ${line}.`)
  return { line, assetId: choice.assetId, severity: choice.severity }
 })
}
