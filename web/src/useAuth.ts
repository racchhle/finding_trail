import Keycloak from 'keycloak-js'
import { onMounted, shallowRef } from 'vue'

import { type API, type Identity } from './api'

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

 async function verifyAPI() {
  busy.value = true
  identity.value = null
  message.value = ''
  try {
   await client.updateToken(30)
   if (!client.token) throw new Error('missing token')
   const response = await fetch('/api/me', {
    headers: { Authorization: `Bearer ${client.token}` },
    cache: 'no-store',
    signal: AbortSignal.timeout(10000),
   })
   if (!response.ok) {
    message.value = response.status === 401
     ? 'Sesi ditolak oleh API. Keluar lalu masuk kembali.'
     : 'API belum tersedia. Coba periksa koneksi kembali.'
    return
   }
   identity.value = await response.json() as Identity
  } catch {
   message.value = 'Sesi atau koneksi API gagal diperiksa. Coba lagi atau masuk kembali.'
  } finally { busy.value = false }
 }

 onMounted(async () => {
  try {
   signedIn.value = await client.init({
    onLoad: 'check-sso', pkceMethod: 'S256', flow: 'standard',
    checkLoginIframe: false,
   })
   if (signedIn.value) await verifyAPI()
  } catch { message.value = 'Keycloak belum dapat dihubungi. Pastikan layanan berjalan, lalu muat ulang halaman.' }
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
  await client.updateToken(30)
  if (!client.token) throw new Error('Sesi berakhir. Silakan masuk kembali.')
  const headers = new Headers(options?.headers)
  headers.set('Authorization', `Bearer ${client.token}`)
  if (options?.body) headers.set('Content-Type', 'application/json')
  const response = await fetch('/api' + path, { ...options, headers, cache: 'no-store', signal: options?.signal ?? AbortSignal.timeout(15000) })
  if (!response.ok) {
   if (response.status === 401) { identity.value = null; message.value = 'Sesi berakhir. Keluar lalu masuk kembali.' }
   const payload = await response.json().catch(() => null) as { error?: unknown } | null
   throw new Error(typeof payload?.error === 'string' ? payload.error : 'Layanan belum tersedia. Coba kembali.')
  }
  return response
 }
 const api: API = {
  async json<T>(path: string, options?: RequestInit): Promise<T> { return (await authorized(path, options)).json() as Promise<T> },
  async blob(path: string, options?: RequestInit) { return (await authorized(path, options)).blob() },
 }
 return { identity, signedIn, busy, message, login, logout, verifyAPI, api }
}
