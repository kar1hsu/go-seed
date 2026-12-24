import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  resourceRules,
  validateSettingValue,
} from '../src/features/system/settings/form.ts'

test('dictionary codes and setting keys use the same underscore-only identifier syntax', () => {
  const { pattern } = resourceRules.code
  for (const code of ['x', 'dev_0001', 'order_status', 'a'.repeat(64)])
    assert.ok(pattern.test(code), code)
  for (const code of [
    '',
    'dev.0001',
    'order.status',
    '_x',
    '1x',
    'a-b',
    'A',
    'a'.repeat(65),
  ])
    assert.equal(pattern.test(code), false, code)
  assert.equal(validateSettingValue('text', 'dev.0001'), '')
  assert.equal(validateSettingValue('json', '{"version":"1.0"}'), '')
})

test('all integer settings use canonical signed 64-bit values', () => {
  for (const value of [
    '-9223372036854775808',
    '-1',
    '0',
    '3651',
    '10001',
    '9223372036854775807',
  ])
    assert.equal(validateSettingValue('integer', value), '', value)
  for (const value of [
    '-9223372036854775809',
    '9223372036854775808',
    '01',
    '-0',
    '1.5',
    ' ',
    '',
    '1e2',
    'abc',
  ])
    assert.equal(
      validateSettingValue('integer', value),
      '请输入 64 位有符号整数',
      value,
    )
})
