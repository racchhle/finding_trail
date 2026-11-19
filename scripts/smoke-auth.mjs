import assert from 'node:assert/strict'
import { randomBytes, createHash } from 'node:crypto'

// HTTP protocol integration test; does not replace browser UI verification.
const publicKC = 'http://localhost:8080'
const transportKC = process.env.SMOKE_KEYCLOAK_URL || 'http://keycloak:8080'
const api = process.env.SMOKE_API_URL || 'http://api:8081'
const realm = '/realms/findingtrail/protocol/openid-connect'
const callback = 'http://localhost:5173/'
const password = process.env.KEYCLOAK_ADMIN_PASSWORD
assert(password, 'KEYCLOAK_ADMIN_PASSWORD must be supplied')
const created = []
let adminToken

function localTransport(url) {
 const parsed = new URL(url)
 assert.equal(parsed.origin, publicKC, 'unexpected identity-provider origin')
 return transportKC + parsed.pathname + parsed.search
}
async function request(path, options = {}) {
 return fetch(transportKC + path, { ...options, signal: AbortSignal.timeout(15000) })
}
async function form(path, values) {
 return request(path, { method:'POST', body:new URLSearchParams(values) })
}
function adminHeaders() { return { Authorization:`Bearer ${adminToken}`, 'Content-Type':'application/json' } }

async function loginCode(username, userPassword, verifier) {
 const challenge = createHash('sha256').update(verifier).digest('base64url')
 const state = randomBytes(16).toString('hex')
 const query = new URLSearchParams({client_id:'findingtrail-web', redirect_uri:callback,
  response_type:'code', scope:'openid', code_challenge:challenge, code_challenge_method:'S256', state})
 const cookies = new Map()
 async function step(url, options = {}) {
  const response = await fetch(localTransport(url), { ...options, redirect:'manual',
   headers:{Cookie:[...cookies].map(([k,v]) => `${k}=${v}`).join('; '), ...options.headers},
   signal:AbortSignal.timeout(15000) })
  for (const value of response.headers.getSetCookie()) {
   const part = value.split(';')[0]
   const equal = part.indexOf('=')
   cookies.set(part.slice(0,equal), part.slice(equal+1))
  }
  return response
 }
 const page = await step(`${publicKC}${realm}/auth?${query}`)
 assert.equal(page.status, 200, 'login form must be available')
 const html = await page.text()
 const action = html.match(/<form[^>]+action="([^"]+)"/i)?.[1]?.replaceAll('&amp;', '&')
 assert(action, 'Keycloak login form action missing')
 let response = await step(action, {method:'POST', body:new URLSearchParams({username, password:userPassword, credentialId:''})})
 for (let redirects = 0; redirects < 8; redirects++) {
  const location = response.headers.get('location')
  assert(location, `login must redirect after credentials (status ${response.status})`)
  const next = new URL(location, publicKC)
  if (next.origin === new URL(callback).origin) {
   assert.equal(next.searchParams.get('state'), state)
   assert(!next.searchParams.has('error'), 'authorization returned an error')
   const code = next.searchParams.get('code')
   assert(code, 'authorization code missing')
   return code
  }
  response = await step(next.href)
 }
 throw new Error('too many login redirects')
}

try {
 const admin = await form('/realms/master/protocol/openid-connect/token', {
  client_id:'admin-cli', grant_type:'password', username:process.env.KEYCLOAK_ADMIN_USERNAME || 'admin', password,
 })
 assert.equal(admin.status, 200, 'local admin authentication failed')
 adminToken = (await admin.json()).access_token
 const unauthorized = await fetch(`${api}/api/me`)
 assert.equal(unauthorized.status, 401)
 assert.equal(unauthorized.headers.get('cache-control'), 'no-store')
 const noPKCE = await request(`${realm}/auth?${new URLSearchParams({client_id:'findingtrail-web', redirect_uri:callback, response_type:'code', scope:'openid'})}`, {redirect:'manual'})
 assert.equal(noPKCE.status, 302, 'PKCE error must redirect to registered callback')
 const pkceError = new URL(noPKCE.headers.get('location'))
 assert.equal(pkceError.origin, new URL(callback).origin)
 assert.equal(pkceError.searchParams.get('error'), 'invalid_request')
 assert.match(pkceError.searchParams.get('error_description'), /code_challenge/)
 assert(!pkceError.searchParams.has('code'))
 const subjects = new Set()
 for (const label of ['pentester', 'developer']) {
  const username = `smoke.${label}.${randomBytes(6).toString('hex')}`
  const userPassword = randomBytes(24).toString('base64url')
  const createdUser = await request('/admin/realms/findingtrail/users', {
   method:'POST', headers:adminHeaders(), body:JSON.stringify({username, enabled:true,
    firstName:'Synthetic', lastName:'Test', email:`${username}@example.invalid`, emailVerified:true,
    credentials:[{type:'password', value:userPassword, temporary:false}]}),
  })
  assert.equal(createdUser.status, 201, 'test user creation failed')
  const userPath = new URL(createdUser.headers.get('location')).pathname
  assert(userPath.startsWith('/admin/realms/findingtrail/users/'))
  created.push(userPath)
  const passwordGrant = await form(`${realm}/token`, {client_id:'findingtrail-web', grant_type:'password', username, password:userPassword})
  assert.equal(passwordGrant.status, 400, 'application password grant must stay disabled')
  const verifier = randomBytes(32).toString('base64url')
  const code = await loginCode(username, userPassword, verifier)
  const exchange = await form(`${realm}/token`, {client_id:'findingtrail-web', grant_type:'authorization_code', code, redirect_uri:callback, code_verifier:verifier})
  assert.equal(exchange.status, 200, 'PKCE code exchange failed')
  const tokens = await exchange.json()
  const identityResponse = await fetch(`${api}/api/me`, {headers:{Authorization:`Bearer ${tokens.access_token}`}})
  assert.equal(identityResponse.status, 200, 'real Keycloak token must be accepted')
  const inaccessibleImport = `${api}/api/projects/00000000-0000-4000-8000-000000000001/imports/preview`
  const deniedImport = await fetch(inaccessibleImport, {method:'POST',headers:{Authorization:`Bearer ${tokens.access_token}`,'Content-Type':'application/json'},body:JSON.stringify({content:'{}'})})
  assert.equal(deniedImport.status,404,'import preview must not expose an inaccessible project')
  const anonymousImport = await fetch(inaccessibleImport,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({content:'{}'})})
  assert.equal(anonymousImport.status,401,'import endpoint must require a real token')
  const inaccessibleActivity = `${api}/api/projects/00000000-0000-4000-8000-000000000001/findings/00000000-0000-4000-8000-000000000002/activity`
  const hiddenActivity = await fetch(inaccessibleActivity,{headers:{Authorization:`Bearer ${tokens.access_token}`}})
  assert.equal(hiddenActivity.status,404,'workflow history must be project-scoped')
  const anonymousActivity = await fetch(inaccessibleActivity)
  assert.equal(anonymousActivity.status,401,'workflow history must require authentication')
  const deniedRetest = await fetch(inaccessibleActivity.replace('/activity','/retests'),{method:'POST',headers:{Authorization:`Bearer ${tokens.access_token}`,'Content-Type':'application/json'},body:JSON.stringify({expectedVersion:0})})
  assert.equal(deniedRetest.status,404,'retest mutation must hide inaccessible findings')
  const inaccessibleProject = `${api}/api/projects/00000000-0000-4000-8000-000000000001`
  for (const suffix of ['/scans','/scan-settings','/scan-schedules']) {
   assert.equal((await fetch(inaccessibleProject+suffix,{headers:{Authorization:`Bearer ${tokens.access_token}`}})).status,404,'scan routes must hide inaccessible projects')
   assert.equal((await fetch(inaccessibleProject+suffix)).status,401,'scan routes must require authentication')
  }
  for (const [suffix,method] of [['/summary','GET'],['/reports/pdf','POST'],['/findings/00000000-0000-4000-8000-000000000002/report-evidence','GET']]) {
   const options = {method,headers:{Authorization:`Bearer ${tokens.access_token}`,'Content-Type':'application/json'}}
   if(method==='POST') options.body=JSON.stringify({findingIds:[],evidenceIds:[],reviewed:true})
   assert.equal((await fetch(inaccessibleProject+suffix,options)).status,404,'report routes must hide inaccessible projects')
   delete options.headers.Authorization
   assert.equal((await fetch(inaccessibleProject+suffix,options)).status,401,'report routes must require authentication')
  }
  const projectResponse = await fetch(`${api}/api/projects`, {headers:{Authorization:`Bearer ${tokens.access_token}`}})
  assert.equal(projectResponse.status,200,'authenticated project route failed')
  assert(Array.isArray((await projectResponse.json()).items))
  const catalogueResponse = await fetch(`${api}/api/catalog`, {headers:{Authorization:`Bearer ${tokens.access_token}`}})
  assert.equal(catalogueResponse.status,200,'authenticated catalogue route failed')
  assert((await catalogueResponse.json()).items.length > 0)
  const previewResponse = await fetch(`${api}/api/redactions`, {method:'POST',headers:{Authorization:`Bearer ${tokens.access_token}`,'Content-Type':'application/json'},body:JSON.stringify({text:'Authorization: Bearer syntheticCredential'})})
  assert.equal(previewResponse.status,200)
  assert(!(await previewResponse.json()).text.includes('syntheticCredential'))
  const identity = await identityResponse.json()
  assert.equal(identity.username, username)
  assert.equal(identity.issuer, `${publicKC}/realms/findingtrail`)
  assert(identity.subject)
  subjects.add(identity.subject)
  const refresh = await form(`${realm}/token`, {client_id:'findingtrail-web', grant_type:'refresh_token', refresh_token:tokens.refresh_token})
  assert.equal(refresh.status, 200, 'session refresh failed')
  const refreshed = await refresh.json()
  const logout = await form(`${realm}/logout`, {client_id:'findingtrail-web', refresh_token:refreshed.refresh_token})
  assert.equal(logout.status, 204, 'session logout failed')
  const afterLogout = await form(`${realm}/token`, {client_id:'findingtrail-web', grant_type:'refresh_token', refresh_token:refreshed.refresh_token})
  assert.equal(afterLogout.status, 400, 'logged-out session must not refresh')
  console.log(`PASS: ${label} authorization code + PKCE, API identity, refresh and logout`)
 }
 assert.equal(subjects.size, 2, 'test accounts must have distinct identities')
 console.log('PASS: mandatory PKCE, disabled password grant, API/import/workflow/report access guards, distinct users')
} finally {
 for (const path of created) {
  const result = await request(path, {method:'DELETE', headers:adminHeaders()})
  assert.equal(result.status, 204, 'temporary smoke user cleanup failed')
 }
}