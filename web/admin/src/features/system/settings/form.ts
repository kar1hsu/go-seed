import type { FormRules } from 'element-plus'
import type { Setting } from './api'
export const resourceRules: FormRules = {
  code: [
    {
      required: true,
      max: 64,
      pattern: /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/,
      message: '最长 64 位小写标识，支持字母、数字、下划线及点分段',
      trigger: 'blur',
    },
  ],
  name: [
    {
      required: true,
      whitespace: true,
      max: 64,
      message: '请输入 1–64 字的名称',
      trigger: 'blur',
    },
  ],
  description: [{ max: 256, message: '说明最多 256 字', trigger: 'blur' }],
}
export function shortensRetention(
  row: Pick<Setting, 'code' | 'value'>,
  next: string,
) {
  return (
    row.code === 'audit.retention_days' &&
    Number(next) > 0 &&
    (row.value === '0' || Number(next) < Number(row.value))
  )
}

export function validateSettingValue(
  type: string,
  value: string,
  rule?: Setting['rule'],
): string {
  if (new TextEncoder().encode(value).length > 4096)
    return '配置值不能超过 4096 字节'
  if (type === 'integer') {
    if (rule) {
      const n = Number(value)
      return Number.isInteger(n) &&
        String(n) === value &&
        n >= rule.min &&
        n <= rule.max
        ? ''
        : `请输入 ${rule.min}–${rule.max} 的整数`
    }
    try {
      const number = BigInt(value)
      if (
        String(number) !== value ||
        number < -(2n ** 63n) ||
        number > 2n ** 63n - 1n
      )
        return '请输入 64 位有符号整数'
    } catch {
      return '请输入 64 位有符号整数'
    }
  }
  if (type === 'boolean' && value !== 'true' && value !== 'false')
    return '请选择布尔值'
  if (type === 'json') {
    try {
      JSON.parse(value)
    } catch {
      return '请输入有效的 JSON'
    }
  }
  return ''
}
