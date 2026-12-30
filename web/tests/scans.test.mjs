import test from 'node:test'
import assert from 'node:assert/strict'
import { startScanPolling, scanIsActive } from '../src/scanPolling.ts'
import { injectionResultLabel, scanLogTime } from '../src/scanTypes.ts'

test('polling waits for completion, never overlaps, and stops on disposal', async t => {
 t.mock.timers.enable({apis:['setTimeout']})
 let calls=0, release
 const pending=new Promise(resolve=>{release=resolve})
 const stop=startScanPolling(async()=>{calls++;if(calls===1)await pending},()=>assert.fail('unexpected polling error'),()=>3000)
 assert.equal(calls,1)
 t.mock.timers.tick(9000)
 assert.equal(calls,1)
 release();await Promise.resolve();await Promise.resolve()
 t.mock.timers.tick(3000)
 assert.equal(calls,2)
 await Promise.resolve();await Promise.resolve()
 stop();t.mock.timers.tick(9000)
 assert.equal(calls,2)
})
test('polling reports errors and schedules a bounded retry',async t=>{
 t.mock.timers.enable({apis:['setTimeout']})
 let errors=0,calls=0
 const stop=startScanPolling(async()=>{calls++;throw new Error('offline')},()=>{errors++},()=>3000)
 await Promise.resolve();await Promise.resolve()
 assert.equal(errors,1)
 t.mock.timers.tick(3000);await Promise.resolve();await Promise.resolve()
 assert.equal(calls,2);assert.equal(errors,2);stop()
})
test('only queued and running scans are active',()=>{
 for(const s of ['queued','running']) assert.equal(scanIsActive(s),true)
 for(const s of ['completed','cancelled','failed','incomplete']) assert.equal(scanIsActive(s),false)
})

test('safe injection summary explains pending, negative, positive, and incomplete checks',()=>{
 assert.equal(injectionResultLabel('running',0),'Sedang diperiksa')
 assert.equal(injectionResultLabel('completed',0),'Tidak ada indikasi')
 assert.equal(injectionResultLabel('completed',2),'2 indikasi · tinjau hasil di bawah')
 assert.equal(injectionResultLabel('incomplete',1),'Belum dapat disimpulkan')
})

test('scan log timestamps use WIB with seconds',()=>{
 assert.equal(scanLogTime('2026-12-09T00:00:00Z'),'07.00.00 WIB')
})
