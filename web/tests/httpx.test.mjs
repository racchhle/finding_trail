import test from 'node:test'
import assert from 'node:assert/strict'
import { readHttpxLine } from '../src/httpxImport.ts'

test('httpx reports keep service identity and only inventory metadata', () => {
  const input = {url:'https://portal.example.test:8443/login', timestamp:'2026-01-15T09:00:00Z', host_ip:'192.0.2.12', a:['192.0.2.12'], status_code:200, tech:['Vue'], asn:{as_number:'AS64512'}, tls:{issuer_cn:'Test CA'},body:'private'}
  const {record} = readHttpxLine(JSON.stringify(input),'staging')
  assert.equal(record.port,8443)
  assert.equal(record.hostname,'portal.example.test')
  assert.equal(record.issuer,'Test CA')
  assert.deepEqual(record.ips,['192.0.2.12'])
  assert.deepEqual(record.technologies,['Vue'])
  assert.equal(record.asn,'AS64512')
  assert.equal('body' in record,false)
  assert.equal(readHttpxLine('{"failed":true}','staging'),null)
  assert.throws(()=>readHttpxLine(JSON.stringify({...input,timestamp:''}),'staging'))
})
