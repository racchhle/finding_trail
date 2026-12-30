export const criticalityLabels = { standard: 'Standar', critical: 'Kritis' } as const
export const exposureLabels = { unknown: 'Belum diketahui', internal: 'Internal', public: 'Publik' } as const

export type AssetTriage = {
  criticality: keyof typeof criticalityLabels
  exposure: keyof typeof exposureLabels
  owner: string
  version: number
}

export type FindingTriage = Pick<AssetTriage, 'criticality' | 'exposure'> & {
  priority: number
  score: number
  confidence: string | null
  reviewedEvidence: boolean
  environment: string
}
