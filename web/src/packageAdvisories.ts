export type InventoryPackage = { ecosystem: string; name: string; version: string }
type Advisory = {
 id: string
 aliases?: string[]
 withdrawn?: string
 summary?: string
 affected?: {
  package: { name: string; ecosystem: string }
  ranges?: { type: string; events: { fixed?: string }[] }[]
 }[]
}

export async function packageAdvisories(pkg: InventoryPackage, signal: AbortSignal) {
 const matches = new Map<string, { id: string; summary: string; fixes: Set<string> }>()
 const pages = new Set<string>()
 let token = ''
 do {
  if (pages.has(token)) throw new Error('OSV mengulang halaman hasil. Coba kembali.')
  pages.add(token)
  const response = await fetch('https://api.osv.dev/v1/query', {
   method: 'POST', signal, credentials: 'omit', referrerPolicy: 'no-referrer',
   headers: { 'Content-Type': 'application/json' },
   body: JSON.stringify({ package: { name: pkg.name, ecosystem: pkg.ecosystem }, version: pkg.version, page_token: token || undefined }),
  })
  if (!response.ok) throw new Error('OSV mengembalikan HTTP ' + response.status + '. Coba kembali.')
  const page: { vulns?: Advisory[]; next_page_token?: string } = await response.json()
  for (const advisory of page.vulns ?? []) {
   if (advisory.withdrawn) continue
   for (const id of [advisory.id, ...(advisory.aliases ?? [])]) {
    if (!/^CVE-\d{4}-\d{4,}$/.test(id)) continue
    const match = matches.get(id) ?? { id, summary: advisory.summary || '', fixes: new Set<string>() }
    for (const affected of advisory.affected ?? []) {
     if (affected.package.name !== pkg.name || affected.package.ecosystem !== pkg.ecosystem) continue
     for (const range of affected.ranges ?? []) {
      if (range.type === 'GIT') continue
      for (const event of range.events) if (event.fixed) match.fixes.add(event.fixed)
     }
    }
    matches.set(id, match)
   }
  }
  token = page.next_page_token ?? ''
 } while (token)
 return [...matches.values()]
}
