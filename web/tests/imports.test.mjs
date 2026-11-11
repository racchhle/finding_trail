import test from 'node:test'
import assert from 'node:assert/strict'
import { canSelectImport, buildImportSelections } from '../src/importRules.ts'

const row = {line:1,templateId:'synthetic',title:'Synthetic',endpoint:'https://example.test/api',sourceSeverity:'high',severity:'high',description:'',recommendation:'',fingerprint:'abc',error:'',duplicateOfLine:0,existingFindingId:'',candidates:[{id:'asset-1',kind:'domain',value:'example.test',environment:'test',ports:'443',path:'/api'}]}
const choice = {assetId:'asset-1',severity:'high'}
test('only valid, scoped, new, explicitly rated rows can be selected', () => {
 assert.equal(canSelectImport(row,choice),true)
 for (const changed of [{error:'bad JSON'},{duplicateOfLine:2},{existingFindingId:'existing'},{candidates:[]}]) assert.equal(canSelectImport({...row,...changed},choice),false)
 assert.equal(canSelectImport(row,{...choice,assetId:'foreign-asset'}),false)
 assert.equal(canSelectImport(row,{...choice,severity:''}),false)
 assert.equal(canSelectImport({...row,sourceSeverity:'unknown',severity:''},choice),true)
})
test('commit selections retain explicit line, asset and final severity', () => {
 assert.deepEqual(buildImportSelections([row],[1],{1:choice}),[{line:1,assetId:'asset-1',severity:'high'}])
 for (const selected of [[],[1,1],[99],Array.from({length:101},(_,i)=>i+1)]) assert.throws(()=>buildImportSelections([row],selected,{1:choice}))
 assert.throws(()=>buildImportSelections([{...row,error:'bad'}],[1],{1:choice}))
 assert.throws(()=>buildImportSelections([row],[1],{}))
})