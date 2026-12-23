import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  shortensRetention,
  validateSettingValue,
} from '../src/features/system/settings/form.ts'

test('built-in bounds do not constrain ordinary integer settings', () => {
  for (const [min, max] of [
    [1, 10000],
    [0, 3650],
  ]) {
    const rule = { min, max }
    for (const value of [min, max])
      assert.equal(validateSettingValue('integer', String(value), rule), '')
    for (const value of [
      min - 1,
      max + 1,
      '01',
      '1.5',
      ' ',
      '',
      '1e2',
      'abc',
    ]) {
      assert.equal(
        validateSettingValue('integer', String(value), rule),
        `请输入 ${min}–${max} 的整数`,
      )
    }
  }
  assert.equal(validateSettingValue('integer', '-1234'), '')
})

test('warn only when the new retention can expire additional logs', () => {
  const check = (value, next) =>
    shortensRetention({ code: 'audit.retention_days', value }, next)
  assert.equal(check('0', '365'), true)
  assert.equal(check('30', '7'), true)
  assert.equal(check('30', '30'), false)
  assert.equal(check('7', '30'), false)
  assert.equal(check('30', '0'), false)
  assert.equal(
    shortensRetention({ code: 'member.login_per_minute', value: '10' }, '1'),
    false,
  )
})
