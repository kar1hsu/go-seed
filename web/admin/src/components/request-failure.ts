import { authMessage } from '../features/auth/store'
import { APIError } from '../lib/http'

class RequestFailure {
  constructor(
    readonly message: string,
    readonly traceId: string,
  ) {}
}

// Strings are local validation messages. Never retain the server's message,
// response body or stack in a component or a toast.
export type Notice = string | RequestFailure

export function requestFailure(cause: unknown, localMessage?: string): Notice {
  // At runtime the error envelope is still untrusted, even with a typed API
  // client. Only numeric codes may take part in the local message lookup.
  const safeCause =
    cause instanceof APIError && typeof cause.code !== 'number'
      ? new APIError('')
      : cause
  const message = localMessage ?? authMessage(safeCause)
  const trace = cause instanceof APIError ? cause.traceId : undefined
  if (
    typeof trace !== 'string' ||
    !/^[a-f0-9]{32}$/i.test(trace) ||
    /^0+$/.test(trace)
  )
    return message
  return new RequestFailure(message, trace)
}

export function displayNotice(value: Notice) {
  return typeof value === 'string' || value instanceof RequestFailure
    ? value
    : requestFailure(value)
}
