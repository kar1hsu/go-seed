export const passwordHint = '至少 8 个字符，最多 72 字节'

export function validPassword(value: string) {
  return (
    !value.includes('\0') &&
    new TextEncoder().encode(value).length <= 72 &&
    Array.from(value).length >= 8
  )
}
