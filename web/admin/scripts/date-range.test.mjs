import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  addDays,
  dayCount,
  localDate,
  localInterval,
  monthGrid,
  monthStart,
  presetRange,
  rangeError,
} from '../src/lib/date-range.ts'

test('quick ranges use complete days through yesterday, including January and leap years', () => {
  const ranges = {
    today: ['2026-01-01', '2026-01-01'],
    yesterday: ['2025-12-31', '2025-12-31'],
    7: ['2025-12-25', '2025-12-31'],
    30: ['2025-12-02', '2025-12-31'],
    month: ['2026-01-01', '2026-01-01'],
    previous: ['2025-12-01', '2025-12-31'],
  }
  for (const [preset, expected] of Object.entries(ranges)) {
    assert.deepEqual(presetRange(preset, '2026-01-01'), expected)
  }
  assert.deepEqual(presetRange('previous', '2024-03-31'), [
    '2024-02-01',
    '2024-02-29',
  ])
  assert.deepEqual(presetRange('month', '2026-12-23'), [
    '2026-12-01',
    '2026-12-23',
  ])
  assert.deepEqual(presetRange('30', '2026-12-23'), [
    '2026-11-23',
    '2026-12-22',
  ])
})

test('calendar stays Monday-first, including six-week months and year boundaries', () => {
  assert.equal(monthStart('2024-03-31', -1), '2024-02-01')
  assert.equal(monthStart('2024-02-29', 12), '2025-02-01')
  const dates = monthGrid('2026-03-01')
  assert.equal(dates.length, 42)
  assert.equal(dates[0], '2026-02-23')
  assert.equal(dates[41], '2026-04-05')
  dates.forEach((date, i) => assert.equal(date, addDays(dates[0], i)))
  assert.equal(monthGrid('2024-01-31')[0], '2024-01-01')
  assert.equal(monthGrid('2024-02-01').includes('2024-02-29'), true)
  assert.equal(monthGrid('2025-01-01')[0], '2024-12-30')
})

test('invalid or incomplete dates stay unconfirmed, with an inclusive 366-day cap', () => {
  const valid = ['2024-01-01', '2024-12-31']
  assert.equal(dayCount(valid), 366)
  assert.equal(rangeError(valid, 366), '')
  for (const bad of [
    ['2026-09-05', ''],
    ['2025-02-29', '2025-03-01'],
    ['2025-02-02', '2025-02-01'],
    ['2026-05-01', '2026-13-01'],
    ['2025-2-1', '2025-02-01'],
    ['2024-01-01', '2025-01-01'],
    ['9999-12-31', '9999-12-31'],
  ])
    assert.ok(rangeError(bad, 366))
  assert.equal(rangeError(['2026-02-28', '2026-02-28'], 366), '')
  assert.deepEqual(localInterval(null), { from: '', to: '' })
})

test('local midnight boundaries follow the browser zone, even on 23- or 25-hour days', () => {
  const original = process.env.TZ
  try {
    process.env.TZ = 'Asia/Shanghai'
    assert.equal(localDate(new Date('2026-12-31T16:00:00Z')), '2027-01-01')
    assert.deepEqual(localInterval(['2026-11-30', '2026-12-01']), {
      from: '2026-11-29T16:00:00.000Z',
      to: '2026-12-01T16:00:00.000Z',
    })
    process.env.TZ = 'America/New_York'
    for (const [date, hours] of [
      ['2026-03-08', 23],
      ['2026-11-01', 25],
    ]) {
      const range = [date, date]
      const { from, to } = localInterval(range)
      assert.equal(dayCount(range), 1)
      assert.equal(rangeError(range, 366), '')
      assert.equal(Date.parse(to) - Date.parse(from), hours * 3600 * 1000)
      assert.equal(localDate(new Date(from)), date)
      assert.equal(localDate(new Date(to)), addDays(date, 1))
    }
    // The API rejects intervals that exceed 366 × 24 hours.
    const longFall = ['2025-11-02', '2026-11-02']
    assert.equal(dayCount(longFall), 366)
    assert.ok(rangeError(longFall, 366))
  } finally {
    if (original === undefined) delete process.env.TZ
    else process.env.TZ = original
  }
})
