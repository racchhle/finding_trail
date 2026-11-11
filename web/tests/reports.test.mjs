import test from 'node:test'
import assert from 'node:assert/strict'
import { reportSelectionError } from '../src/reportRules.ts'
test('report proof is explicit, unique, bounded, and belongs to selected findings', () => {
 assert.equal(reportSelectionError([], [], {}), '')
 assert.equal(reportSelectionError(['f'], [], {e:'f'}), '')
 assert.equal(reportSelectionError(['f'], ['e'], {e:'f'}), '')
 assert.ok(reportSelectionError([], ['e'], {e:'f'}))
 assert.ok(reportSelectionError(['f'], ['foreign'], {e:'f'}))
 assert.ok(reportSelectionError(['f','f'], [], {}))
 assert.ok(reportSelectionError(['f'], ['e','e'], {e:'f'}))
 assert.ok(reportSelectionError(Array.from({length:51},(_,i)=>String(i)), [], {}))
})
