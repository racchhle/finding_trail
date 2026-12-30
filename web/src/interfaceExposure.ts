export type HTTPObservation = {
 url: string
 title: string
 status: number | null
 sources: string[]
 lastSeen: string
 evidenceId?: string
}

const categories = [
 { key: 'admin', label: 'Panel admin', title: /\b(?:administration|admin(?:istrator)?\s+(?:panel|console|portal|login|dashboard)|control panel)\b/i },
 { key: 'debug', label: 'Halaman debug', title: /\b(?:debug(?:ger|\s+(?:console|toolbar|page))?|stack trace|exception report|development error)\b/i },
 { key: 'api', label: 'Dokumentasi API', title: /\b(?:swagger\s*(?:ui)?|openapi|api\s+(?:documentation|docs|reference)|redoc)\b/i },
] as const

export function findInterfaceCandidates(observations: HTTPObservation[]) {
 const candidates = new Map<string, HTTPObservation & { category: typeof categories[number]['key']; label: string; login: boolean }>()
 for (const observation of observations) {
  let url: URL
  try { url = new URL(observation.url) } catch { continue }
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) continue
  url.search = ''
  url.hash = ''
  const displayURL = url.toString()
  for (const category of categories) {
   if (!category.title.test(observation.title)) continue
   const key = category.key + ' ' + displayURL
   const previous = candidates.get(key)
   if (previous && previous.lastSeen >= observation.lastSeen) {
    previous.evidenceId ??= observation.evidenceId
    continue
   }
   candidates.set(key, {
    ...observation, evidenceId: observation.evidenceId ?? previous?.evidenceId, url: displayURL, category: category.key, label: category.label,
    login: category.key === 'admin' && /\b(?:log[ -]?in|sign[ -]?in)\b/i.test(observation.title),
   })
  }
 }
 return [...candidates.values()].sort((a,b) => b.lastSeen.localeCompare(a.lastSeen))
}
