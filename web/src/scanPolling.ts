export function scanIsActive(status: string) { return status === 'queued' || status === 'running' }

export function startScanPolling(refresh: () => Promise<void>, onError: (error: unknown) => void, delay: () => number) {
 let stopped = false
 let timer: ReturnType<typeof setTimeout> | undefined
 async function tick() {
  try { await refresh() } catch (error) { if (!stopped) onError(error) }
  if (!stopped) timer = setTimeout(tick, delay())
 }
 void tick()
 return () => { stopped = true; if (timer !== undefined) clearTimeout(timer) }
}
