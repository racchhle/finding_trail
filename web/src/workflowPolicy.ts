export function workflowCapabilities(pentester: boolean, status: string) {
 const active = status === 'confirmed' || status === 'in_progress'
 return {
  assign: pentester && active,
  criteria: pentester && active,
  remediate: !pentester && active,
  request: !pentester && status === 'in_progress',
  retest: pentester && status === 'ready_for_retest',
 }
}
export const activityLabels: Record<string,string> = {
 assignment: 'Penugasan developer',
 criteria: 'Kriteria retest ditetapkan',
 remediation: 'Catatan perbaikan',
 retest_requested: 'Retest diminta',
 retest_failed: 'Retest gagal',
 retest_passed: 'Retest lulus',
}