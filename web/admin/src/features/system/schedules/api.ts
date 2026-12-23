import { api } from '../../../lib/http'
import { unwrap, type Query } from '../api'
import type { components } from '../../../api/generated/schema'
type Schemas = components['schemas']
export type Schedule = Schemas['ScheduleRecord']
export type Kind = Schemas['ScheduleKind']
const header = { 'X-GoSeed-CSRF': '1' as const }
export const schedules = {
  list: (query: Query) =>
    unwrap(api.GET('/admin-api/v1/system/schedules', { params: { query } })),
  create: (body: Schemas['CreateScheduleRequest']) =>
    unwrap(
      api.POST('/admin-api/v1/system/schedules', { params: { header }, body }),
    ),
  update: (id: string, body: Schemas['UpdateScheduleRequest']) =>
    unwrap(
      api.PUT('/admin-api/v1/system/schedules/{id}', {
        params: { path: { id }, header },
        body,
      }),
    ),
  remove: (id: string, revision: string) =>
    unwrap(
      api.DELETE('/admin-api/v1/system/schedules/{id}', {
        params: { path: { id }, query: { revision }, header },
      }),
    ),
  run: (id: string, body: Schemas['RunScheduleRequest']) =>
    unwrap(
      api.POST('/admin-api/v1/system/schedules/{id}/run', {
        params: { path: { id }, header },
        body,
      }),
    ),
}
