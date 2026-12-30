const endpoint = 'https://services.nvd.nist.gov/rest/json/cves/2.0'
const day = 86_400_000
const listSize = 40
type Metric = { type?: string; baseSeverity?: string; cvssData?: { baseSeverity?: string } }
type Entry = {
 id: string
 published: string
 descriptions: { lang: string; value: string }[]
 metrics?: Record<string, Metric[]>
}
type Page = { totalResults: number; vulnerabilities: { cve: Entry }[] }
export type Advisory = { id: string; published: string; summary: string; severity: string }
export type Feed = { asOf: number; week: number; month: number; items: Advisory[] }

async function page(days: number, asOf: number, count: number, offset = 0): Promise<Page> {
 const params = new URLSearchParams({
  pubStartDate: new Date(asOf - days * day).toISOString(),
  pubEndDate: new Date(asOf).toISOString(),
  resultsPerPage: String(count), startIndex: String(offset)
 })
 const response = await fetch(endpoint + '?noRejected&' + params, {
  credentials: 'omit', referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(20000)
 })
 if (!response.ok) throw new Error(response.status === 429 || response.status === 403
  ? 'NVD membatasi permintaan. Coba lagi dalam satu menit.'
  : 'Feed NVD sedang tidak tersedia.')
 return response.json()
}

function advisory({ cve }: { cve: Entry }): Advisory {
 const metrics = cve.metrics || {}
 const versions = ['cvssMetricV40','cvssMetricV31','cvssMetricV30','cvssMetricV2']
 const ratings = versions.map(key => metrics[key]).find(entries => entries?.length) || []
 const rating = ratings.find(entry => entry.type === 'Primary') || ratings[0]
 return {
  id: cve.id, published: cve.published,
  summary: cve.descriptions.find(d => d.lang === 'en')?.value || cve.descriptions[0]?.value || '',
  severity: rating?.cvssData?.baseSeverity || rating?.baseSeverity || 'Belum dinilai'
 }
}

async function download(): Promise<Feed> {
 const asOf = Date.now()
 const [week, month] = await Promise.all([page(7, asOf, 1), page(30, asOf, 1)])
 // NVD orders CVEs by ascending publication date. Read the tail of the same window.
 const latest = month.totalResults <= 1 ? month : await page(30, asOf, listSize, Math.max(0, month.totalResults-listSize))
 return { asOf, week: week.totalResults, month: month.totalResults, items: latest.vulnerabilities.map(advisory).reverse() }
}

let cached: Feed | undefined
let pending: Promise<Feed> | undefined
export async function getCveFeed(refresh = false): Promise<Feed> {
 if (cached && Date.now()-cached.asOf < (refresh ? 60_000 : 15*60_000)) return cached
 if (!pending) pending = download().then(feed => { cached = feed; return feed }).finally(() => { pending = undefined })
 return pending
}
