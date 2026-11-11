import test from 'node:test'
import assert from 'node:assert/strict'
import { workflowCapabilities } from '../src/workflowPolicy.ts'

test('pentester assigns and defines criteria, developer fixes and requests, pentester decides retest', () => {
 const tester = workflowCapabilities(true,'confirmed')
 assert.equal(tester.assign,true); assert.equal(tester.criteria,true); assert.equal(tester.remediate,false); assert.equal(tester.request,false); assert.equal(tester.retest,false)
 const developer = workflowCapabilities(false,'confirmed')
 assert.equal(developer.remediate,true); assert.equal(developer.assign,false); assert.equal(developer.criteria,false); assert.equal(developer.request,false)
 assert.equal(workflowCapabilities(false,'in_progress').request,true)
 assert.equal(workflowCapabilities(true,'ready_for_retest').retest,true)
 assert.equal(workflowCapabilities(false,'ready_for_retest').retest,false)
})
test('pending retests block remediation and criteria edits; draft and terminal records have no M4 actions', () => {
 for (const isTester of [true,false]) {
  for (const status of ['draft','closed','false_positive','unknown']) assert.equal(Object.values(workflowCapabilities(isTester,status)).some(Boolean),false)
  const pending = workflowCapabilities(isTester,'ready_for_retest')
  assert.equal(pending.assign,false); assert.equal(pending.criteria,false); assert.equal(pending.remediate,false); assert.equal(pending.request,false)
 }
})