import test from 'node:test'
import assert from 'node:assert/strict'
import { packageAdvisories } from '../src/packageAdvisories.ts'

test('matches CVE aliases across pages and keeps fixes scoped to the queried package', async t => {
 const pkg = { name: 'fixture', ecosystem: 'npm' }
 const advisory = { id: 'GHSA-fixture', aliases: ['CVE-2025-12345'], affected: [
  { package: pkg, ranges: [{ type: 'SEMVER', events: [{ fixed: '2.0.0' }] }] },
  { package: { ...pkg, name: 'other' }, ranges: [{ type: 'SEMVER', events: [{ fixed: '9' }] }] },
 ] }
 const pages = [{ vulns: [advisory], next_page_token: 'next' }, { vulns: [
  advisory, { id: 'CVE-2025-22222', withdrawn: '2025-12-01' },
 ] }]
 const calls = []
 t.mock.method(globalThis, 'fetch', async (_, options) => {
  calls.push(JSON.parse(options.body))
  return Response.json(pages.shift())
 })
 const results = await packageAdvisories({ ...pkg, version: '1.0' }, new AbortController().signal)
 assert.deepEqual(calls, [{ package: pkg, version: '1.0' }, { package: pkg, version: '1.0', page_token: 'next' }])
 assert.deepEqual(results.map(row => [row.id, ...row.fixes]), [['CVE-2025-12345', '2.0.0']])
})
