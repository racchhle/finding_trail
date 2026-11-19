function text(value: unknown) { return typeof value === 'string' ? value.trim() : '' }
function list(value: unknown): string[] { return Array.isArray(value) ? value.map(text).filter(Boolean) : [] }

export function readHttpxLine(line: string, environment: string) {
  const row = JSON.parse(line)
  if (!row || typeof row !== 'object' || Array.isArray(row)) throw new Error('Harus berupa objek httpx.')
  if (row.failed === true) return null
  const url = new URL(row.url)
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('URL layanan tidak valid.')
  const observedAt = text(row.timestamp)
  if (!observedAt || !Number.isFinite(Date.parse(observedAt)) || !/(Z|[+-]\d\d:\d\d)$/i.test(observedAt)) throw new Error('Timestamp harus mencantumkan zona waktu.')
  const hostIP = text(row.host_ip || row.host)
  const ips = [...list(row.a), ...list(row.aaaa)]
  if (hostIP.includes(':') || /^\d+(\.\d+){3}$/.test(hostIP)) ips.push(hostIP)
  return {
    record: {
      hostname: url.hostname.replace(/^\[|\]$/g,''), environment, port: Number(url.port || (url.protocol === 'https:' ? 443 : 80)),
      observedAt, status: row.status_code, title: text(row.title), ips: [...new Set(ips)],
      asn: text(row.asn?.as_number), provider: [text(row.asn?.as_name),text(row.cdn_name)].filter(Boolean).join(' · '),
      technologies: [...new Set([...list(row.tech),text(row.webserver)].filter(Boolean))],
      issuer: text(row.tls?.issuer_cn) || list(row.tls?.issuer_org).join(', '),
      certificateName: text(row.tls?.subject_cn) || list(row.tls?.subject_an)[0],
      expiresAt: row.tls?.not_after || undefined
    },
    screenshot: text(row.screenshot_bytes)
  }
}

export async function httpxThumbnail(encoded: string) {
  const bytes = Uint8Array.from(atob(encoded), ch => ch.charCodeAt(0))
  const png = bytes[0] === 137 && bytes[1] === 80 && bytes[2] === 78 && bytes[3] === 71
  const jpeg = bytes[0] === 255 && bytes[1] === 216 && bytes[2] === 255
  if (!png && !jpeg) throw new Error('Screenshot harus PNG atau JPEG.')
  const image = await createImageBitmap(new Blob([bytes], {type: png ? 'image/png' : 'image/jpeg'}))
  try {
    const scale = Math.min(1,320/image.width,200/image.height)
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1,Math.round(image.width*scale))
    canvas.height = Math.max(1,Math.round(image.height*scale))
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('Gagal membuat thumbnail.')
    ctx.drawImage(image,0,0,canvas.width,canvas.height)
    return canvas.toDataURL('image/jpeg',0.65)
  } finally { image.close() }
}
