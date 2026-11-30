import assert from 'node:assert/strict'
import { test } from 'node:test'
import { format, signed, sortQuotes } from './quotes'
import type { Quote } from './types'
const rows = [
  { code: '0050', name: '元大台灣50', close: 60, pe: null, yield: null },
  { code: '2330', name: '台積電', close: 1000, pe: 20, yield: 2 },
  { code: '2317', name: '鴻海', close: null, pe: 11, yield: 3 },
] as Quote[]
test('代號前導零、中文名稱與基本面篩選', () => {
  assert.deepEqual(sortQuotes(rows, '0050', 'code', false, null, null), [rows[0]])
  assert.deepEqual(sortQuotes(rows, '積電', 'code', false, 22, 1), [rows[1]])
  assert.deepEqual(sortQuotes(rows, '', 'code', false, 15, 2), [rows[2]])
})
test('排序將缺值置底，呈現含正負號及零值', () => {
  assert.deepEqual(sortQuotes(rows, '', 'close', true, null, null), [rows[1], rows[0], rows[2]])
  assert.deepEqual(sortQuotes(rows, '', 'close', false, null, null), rows)
  assert.equal(format(null, '%'), '—')
  assert.equal(signed(0, '%'), '0%')
  assert.equal(signed(2, '%'), '+2%')
  assert.equal(signed(-2, '%'), '-2%')
})
