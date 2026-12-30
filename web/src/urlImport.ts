export type ImportedPage = { url: string; title: string; status: number }

export function readURLReport(raw: string, source: 'Sitemap' | 'Crawler') {
  const pages: ImportedPage[] = []
  let skipped = 0
  function append(value: unknown, title: unknown = '', status: unknown = 0) {
    if (typeof value !== 'string') { skipped++; return }
    let url: URL
    try { url = new URL(value) } catch { skipped++; return }
    if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password) { skipped++; return }
    url.search = url.hash = ''
    pages.push({ url: url.href, title: typeof title === 'string' ? title : '', status: Number(status) || 0 })
    if (pages.length > 500) throw new Error('Gunakan laporan dengan maksimal 500 URL per impor.')
  }
  if (source === 'Sitemap') {
    if (/<!DOCTYPE/i.test(raw)) throw new Error('DOCTYPE tidak didukung.')
    const xml = new DOMParser().parseFromString(raw, 'application/xml')
    if (xml.documentElement.localName !== 'urlset' || xml.getElementsByTagName('parsererror').length) throw new Error('Pilih sitemap XML berupa urlset.')
    for (const entry of xml.documentElement.children) {
      if (entry.localName === 'url') append(Array.from(entry.children).find(el => el.localName === 'loc')?.textContent?.trim())
    }
  } else {
    for (const [i,line] of raw.split(/\r?\n/).entries()) {
      if (!line.trim()) continue
      let row
      try { row = JSON.parse(line) } catch { throw new Error('JSON tidak valid pada baris ' + (i+1)) }
      append(row?.request?.endpoint ?? row?.url, row?.title, row?.response?.status_code ?? row?.status_code)
    }
  }
  return { pages, skipped }
}
