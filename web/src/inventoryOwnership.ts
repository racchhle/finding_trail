export const ownershipLabels = {
  pending: 'Perlu ditinjau',
  confirmed: 'Kepemilikan terkonfirmasi',
  excluded: 'Dikecualikan',
} as const

export type OwnershipStatus = keyof typeof ownershipLabels

export type InventoryOwnership = {
  status: OwnershipStatus
  version: number
  note: string | null
  reviewer: string | null
  reviewedAt: string | null
  sources: string[]
}
