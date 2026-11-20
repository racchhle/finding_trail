import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
 plugins: [vue()],
 server: {
  port: 5173,
  strictPort: true,
  proxy: {
   '/api': { target: 'http://api:8081' },
   '^/monitor/certspotter$': {
    target: 'http://prometheus:9090',
    proxyTimeout: 5000,
    rewrite: () => '/api/v1/query?' + new URLSearchParams({
     query: 'count(delta(certspotter_log_download_position{job="certspotter"}[10m]) > 0) and on() (up{job="certspotter"} == 1) and on() (node_textfile_scrape_error{job="certspotter"} == 0) and on() (time() - node_textfile_mtime_seconds{job="certspotter",file=~".*certspotter[.]prom"} < 180)',
    }),
    headers: { cookie: '', authorization: '' },
   },
  },
 },
})
