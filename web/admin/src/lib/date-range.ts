// Keep calendar dates free of offsets until a request needs a time interval.
export type DateRange = [string, string]
export const presets = [
  ['today', '今日'],
  ['yesterday', '昨日'],
  ['7', '近 7 天'],
  ['30', '近 30 天'],
  ['month', '本月'],
  ['previous', '上月'],
] as const
export type Preset = (typeof presets)[number][0]

export function localDate(now = new Date()) {
  return [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, '0'),
    String(now.getDate()).padStart(2, '0'),
  ].join('-')
}

const dayTime = (date: string) => Date.parse(date + 'T00:00:00Z')
const dayMs = 86_400_000

export function addDays(date: string, amount: number) {
  return new Date(dayTime(date) + amount * dayMs).toISOString().slice(0, 10)
}
export function dayCount([start, end]: DateRange) {
  return (dayTime(end) - dayTime(start)) / dayMs + 1
}

export function monthStart(date: string, offset = 0) {
  const d = new Date(dayTime(date))
  d.setUTCMonth(d.getUTCMonth() + offset, 1)
  return d.toISOString().slice(0, 10)
}
export function monthGrid(date: string) {
  const first = monthStart(date)
  const weekday = (new Date(dayTime(first)).getUTCDay() + 6) % 7
  return Array.from({ length: 42 }, (_, i) => addDays(first, i - weekday))
}

export function presetRange(preset: Preset, today: string): DateRange {
  switch (preset) {
    case 'today':
      return [today, today]
    case 'month':
      return [monthStart(today), today]
    case 'previous':
      return [monthStart(today, -1), addDays(monthStart(today), -1)]
    default:
      return [
        addDays(today, preset === 'yesterday' ? -1 : -Number(preset)),
        addDays(today, -1),
      ]
  }
}

export function localInterval(range: DateRange | null) {
  if (!range) return { from: '', to: '' }
  const midnight = (date: string) => new Date(date + 'T00:00:00').toISOString()
  return { from: midnight(range[0]), to: midnight(addDays(range[1], 1)) }
}

export function validDate(value: string) {
  return (
    /^[1-9]\d{3}-\d{2}-\d{2}$/.test(value) &&
    Number.isFinite(dayTime(value)) &&
    addDays(value, 0) === value
  )
}

export function rangeError(range: DateRange, maxDays?: number) {
  const [start, end] = range
  if (!start || !end) return '请选择开始和结束日期'
  if (!validDate(start) || !validDate(end))
    return '请输入有效日期，格式为 YYYY-MM-DD'
  if (end < start) return '开始日期不能晚于结束日期'
  if (maxDays && dayCount(range) > maxDays)
    return '最多可选择 ' + maxDays + ' 天'
  if (end === '9999-12-31') return '日期超出支持范围'
  // The API also checks elapsed hours. A fall-back transition can add an hour.
  const { from, to } = localInterval(range)
  const duration = Date.parse(to) - Date.parse(from)
  if (new Date(from).getUTCFullYear() < 1000 || duration <= 0)
    return '日期超出支持范围'
  if (maxDays && duration > maxDays * dayMs)
    return '因夏令时超出时限，请缩短一天'
  return ''
}
