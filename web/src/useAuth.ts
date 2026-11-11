import Keycloak from 'keycloak-js'
import { onMounted, shallowRef } from 'vue'

type Identity = { subject: string; issuer: string; username: string }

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

 return { identity, signedIn, busy, message, login, logout, verifyAPI }
}