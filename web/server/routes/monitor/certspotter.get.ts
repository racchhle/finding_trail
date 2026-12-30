import { defineEventHandler } from 'h3'

const params = new URLSearchParams({
 query: 'count(delta(certspotter_log_download_position{job="certspotter"}[10m]) > 0) and on() (up{job="certspotter"} == 1) and on() (node_textfile_scrape_error{job="certspotter"} == 0) and on() (time() - node_textfile_mtime_seconds{job="certspotter",file=~".*certspotter[.]prom"} < 180)',
})

// Send only the fixed query to Prometheus, without browser credentials.
export default defineEventHandler(() =>
 fetch('http://prometheus:9090/api/v1/query?' + params, {
  signal: AbortSignal.timeout(5000),
 }),
)
