import { request } from '@/kernel/http'

export type FormFieldType =
  | 'text'
  | 'textarea'
  | 'number'
  | 'money'
  | 'date'
  | 'datetime'
  | 'select'
  | 'dict'
  | 'user'
  | 'dept'
  | 'switch'

export interface FormFieldOption {
  label: string
  value: string
}

export interface FormField {
  key: string
  label: string
  type: FormFieldType
  required?: boolean
  placeholder?: string
  options?: Array<FormFieldOption | string>
  dictCode?: string
  unit?: string
  precision?: number
  group?: string
  span?: number
  format?: string
  readonly?: boolean
  sort?: number
}

export interface BizObjectOption {
  code: string
  name: string
  module?: string
  formSchema?: FormField[]
}

export const GENERAL_BIZ_TYPE_FILTER = '__general__'

export function normalizeFieldOptions(options?: Array<FormFieldOption | string>): FormFieldOption[] {
  if (!options) return []
  return options
    .map((o) => {
      if (typeof o === 'string') {
        const v = o.trim()
        return { label: v, value: v }
      }
      const label = (o.label || o.value || '').trim()
      const value = (o.value || o.label || '').trim()
      return { label, value }
    })
    .filter((o) => o.value !== '')
}

export interface UserOption {
  id: string
  username: string
  nickname: string
}

export interface RoleOption {
  id: string
  code: string
  name: string
}

export interface DeptOption {
  id: string
  parentId?: string
  name: string
  leader: string
}

export const listUserOptions = (keyword = '') =>
  request<UserOption[]>({ url: '/workflow/options/users', method: 'GET', params: { keyword } })

export const listRoleOptions = () =>
  request<RoleOption[]>({ url: '/workflow/options/roles', method: 'GET' })

export const listDeptOptions = () =>
  request<DeptOption[]>({ url: '/workflow/options/depts', method: 'GET' })

export const listBizObjectOptions = () =>
  request<BizObjectOption[]>({ url: '/workflow/options/biz-objects', method: 'GET' })
