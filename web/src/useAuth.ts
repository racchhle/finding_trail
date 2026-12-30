import Keycloak from 'keycloak-js'
import { onMounted, onUnmounted, shallowRef } from 'vue'

import { type API, type Identity } from './api'

const idleTimeout = 30 * 60_000
const activityEvents = ['pointerdown', 'keydown', 'scroll'] as const

export function useAuth() {
 const client = new Keycloak({
  url: import.meta.env.VITE_KEYCLOAK_URL || 'http://localhost:8080',
  realm: 'findingtrail',
  clientId: 'findingtrail-web',
 })
 const identity = shallowRef<Identity | null>(null)
 const signedIn = shallowRef(false)
 const busy = shallowRef(true)
 const message = shallowRef('')
 const expiredMessage = 'Sesi berakhir. Silakan masuk kembali.'
 let sessionEnded = false
 let lastActivity = 0
 let idleTimer: number | undefined
 let refreshTimer: number | undefined
 onUnmounted(stopSessionTracking)

 function isIdle() {
  return Date.now() - lastActivity >= idleTimeout
 }

 function checkIdle() {
  if (isIdle()) {
   void expireSession()
   return
  }
  idleTimer = window.setTimeout(checkIdle, idleTimeout - (Date.now() - lastActivity))
 }

 function recordActivity() {
  if (isIdle()) void expireSession()
  else lastActivity = Date.now()
 }

 async function maintainSession() {
  if (sessionEnded || !signedIn.value) return
  if (isIdle()) {
   await expireSession()
   return
  }
  if (document.visibilityState !== 'visible') return
  try {
   await client.updateToken(60)
  } catch {
   // Retry transient refresh errors on the next check.
   if (!client.refreshToken) await expireSession()
  }
 }

 function startSessionTracking() {
  lastActivity = Date.now()
  idleTimer = window.setTimeout(checkIdle, idleTimeout)
  refreshTimer = window.setInterval(maintainSession, 30_000)
  for (const event of activityEvents) window.addEventListener(event, recordActivity, { passive: true, capture: true })
  document.addEventListener('visibilitychange', maintainSession)
 }

 function stopSessionTracking() {
  window.clearTimeout(idleTimer)
  window.clearInterval(refreshTimer)
  for (const event of activityEvents) window.removeEventListener(event, recordActivity, true)
  document.removeEventListener('visibilitychange', maintainSession)
 }


 function markSessionEnded() {
  sessionEnded = true
  stopSessionTracking()
  identity.value = null
  signedIn.value = false
  message.value = expiredMessage
 }

 async function expireSession() {
  if (sessionEnded) return
  markSessionEnded()
  busy.value = true
  try {
   if (client.authenticated) await client.logout({ redirectUri: window.location.origin + '/' })
  } catch {
   // The local session still needs to end if Keycloak logout fails.
  } finally {
   await client.clearToken()
   busy.value = false
  }
 }

 client.onAuthLogout = () => { if (signedIn.value) markSessionEnded() }

 async function verifyAPI() {
  busy.value = true
  identity.value = null
  message.value = ''
  try {
   const response = await authorized('/me', {
    signal: AbortSignal.timeout(10000),
   })
   const verifiedIdentity = await response.json() as Identity
   if (!sessionEnded) identity.value = verifiedIdentity
  } catch {
   if (!sessionEnded) message.value = 'Sesi atau koneksi API gagal diperiksa. Coba lagi atau masuk kembali.'
  } finally { busy.value = false }
 }

 onMounted(async () => {
  try {
   const authenticated = await client.init({
    onLoad: 'check-sso', pkceMethod: 'S256', flow: 'standard',
    checkLoginIframe: false,
   })
   signedIn.value = authenticated && !sessionEnded
   if (signedIn.value) {
    startSessionTracking()
    await verifyAPI()
   }
  } catch {
   if (!sessionEnded) message.value = 'Keycloak belum dapat dihubungi. Pastikan layanan berjalan, lalu muat ulang halaman.'
  }
  finally { busy.value = false }
 })

 async function login() {
  busy.value = true
  message.value = ''
  try { await client.login({ redirectUri: window.location.origin + '/' }) }
  catch { message.value = 'Login gagal dimulai. Muat ulang halaman dan coba lagi.'; busy.value = false }
 }

 async function logout() {
  busy.value = true
  try { await client.logout({ redirectUri: window.location.origin + '/' }) }
  catch { message.value = 'Logout gagal. Coba kembali.'; busy.value = false }
 }

 async function authorized(path: string, options?: RequestInit) {
  if (sessionEnded) throw new Error(expiredMessage)
  if (isIdle() || !client.refreshToken) {
   await expireSession()
   throw new Error(expiredMessage)
  }
  try {
   await client.updateToken(30)
  } catch (error) {
   if (!client.refreshToken) await expireSession()
   throw error
  }
  if (sessionEnded) throw new Error(expiredMessage)
  const token = client.token
  if (!token) {
   await expireSession()
   throw new Error(expiredMessage)
  }
  const headers = new Headers(options?.headers)
  headers.set('Authorization', `Bearer ${token}`)
  if (options?.body) headers.set('Content-Type', 'application/json')
  const response = await fetch('/api' + path, { ...options, headers, cache: 'no-store', signal: options?.signal ?? AbortSignal.timeout(15000) })
  if (!response.ok) {
   if (response.status === 401 && token === client.token) {
    await expireSession()
    throw new Error(expiredMessage)
   }
   const payload = await response.json().catch(() => null) as { error?: unknown } | null
   throw new Error(typeof payload?.error === 'string' ? payload.error : 'Layanan belum tersedia. Coba kembali.')
  }
  return response
 }
 const api: API = {
  async json<T>(path: string, options?: RequestInit): Promise<T> {
   const response = await authorized(path, options)
   try { return await response.json() as T }
   catch (error) {
    if (error instanceof SyntaxError) throw new Error('Respons API kosong atau tidak lengkap. Muat ulang data untuk memastikan hasil operasi.')
    throw error
   }
  },
  async blob(path: string, options?: RequestInit) { return (await authorized(path, options)).blob() },
 }
 return { identity, signedIn, busy, message, login, logout, verifyAPI, api }
}
