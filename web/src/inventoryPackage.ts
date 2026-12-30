import type { InventoryPackage } from './packageAdvisories'

// Only map fingerprints with an unambiguous package identity and an exact release.
const npmPackages: Record<string,string> = {
  jquery: 'jquery', 'jquery ui': 'jquery-ui', lodash: 'lodash', bootstrap: 'bootstrap',
  'vue.js': 'vue', react: 'react', angularjs: 'angular', moment: 'moment', 'moment.js': 'moment'
}

export function inventoryPackage(label: string): InventoryPackage | undefined {
  const match = /^(.+?)(?:\s*[:/@]\s*|\s+)v?(\d+\.\d+\.\d+(?:-[\da-z.-]+)?(?:\+[\da-z.-]+)?)$/i.exec(label.trim())
  if (!match) return
  const name = npmPackages[match[1].trim().toLowerCase()]
  if (typeof name === 'string') return { ecosystem: 'npm', name, version: match[2] }
}
