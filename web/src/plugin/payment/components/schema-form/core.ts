import Ajv2020 from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

export type Scalar = string | number | boolean
export type Model = Record<string, unknown>
export type Path = (string | number)[]
export type Errors = Record<string, string>
export interface Schema {
  $id?: string
  $schema?: string
  type: 'object' | 'array' | 'string' | 'boolean' | 'integer' | 'number'
  title?: string
  description?: string
  required?: string[]
  properties?: Record<string, Schema>
  items?: Schema
  enum?: Scalar[]
  oneOf?: { const: Scalar; title?: string }[]
  default?: unknown
  examples?: unknown[]
  writeOnly?: boolean
  minLength?: number
  pattern?: string
  format?: string
  'x-order'?: string[]
  'x-ui'?: {input_type?: string; validate_type?: string; placeholder?: string; rows?: number}
}

export function keys(s: Schema) {
  const props = s.properties ?? {}
  return [...new Set([...(s['x-order'] ?? []), ...Object.keys(props)])].filter(k => Object.hasOwn(props,k))
}

export function control(s: Schema) {
  return s['x-ui']?.input_type ?? (s.writeOnly ? 'password' :
    s.oneOf || s.enum ? 'select' : s.type === 'boolean' ? 'switch' :
    ['number','integer'].includes(s.type) ? 'number' : 'text')
}

export function choices(s: Schema) {
  const source = s.type === 'array' && s.items ? s.items : s
  return source.oneOf?.map(x => ({value:x.const,label:x.title ?? String(x.const)})) ??
    source.enum?.map(value => ({value,label:String(value)})) ?? []
}

export function placeholder(s: Schema) {
  return s['x-ui']?.placeholder ?? String(s.writeOnly ? '' : s.examples?.[0] ?? '')
}

export function pointer(path: Path) {
  return path.map(k => '/' + String(k).replaceAll('~','~0').replaceAll('/','~1')).join('')
}

export function get(root: unknown, path: Path): unknown {
  return path.reduce<unknown>((v,k) => v && typeof v === 'object' && Object.hasOwn(v,k)
    ? (v as Model)[k] : undefined, root)
}

export function update(root: Model, path: Path, value: unknown): Model {
  function patch(current: unknown, index: number): unknown {
    if (index === path.length) return value
    const k = path[index]
    const next = patch(get(current,[k]), index+1)
    if (typeof k === 'number') {
      const copy = Array.isArray(current) ? [...current] : []
      copy[k] = next
      return copy
    }
    const copy = {...(current as Model), [k]: next}
    if (next === undefined || next === '') delete copy[k]
    return copy
  }
  return patch(root,0) as Model
}

export function defaults(s: Schema, current?: unknown): unknown {
  if (current === undefined && !s.writeOnly && s.default !== undefined)
    current = JSON.parse(JSON.stringify(s.default))
  if (s.type === 'array' && s.items && Array.isArray(current))
    return current.map(v => defaults(s.items!,v))
  if (s.type !== 'object') return current
  const result: Model = {...(current as Model)}
  for (const k of keys(s)) {
    const child = s.properties![k]
    const next = defaults(child,get(current,[k]))
    if (next === undefined || (!s.required?.includes(k) && (next === '' ||
        (child.type === 'object' && Object.keys(next as Model).length === 0)))) {
      delete result[k]
    } else Object.defineProperty(result,k,{value:next,enumerable:true,writable:true,configurable:true})
  }
  return result
}

export function newItem(schema: Schema) {
  return defaults(schema) ?? (schema.type === 'boolean' ? false : schema.type === 'array' ? [] : '')
}

const rules: Record<string, RegExp> = {
  Phone: /^1[3-9]\d{9}$/,
  Email: /^[^\s@]+@[^\s@]+\.[^\s@]+$/,
  Domain: /^(?:[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?\.)+[a-z]{2,}$/i,
  Url: /^https?:\/\/[^\s/]+/,
  RsaPrivate: /-----BEGIN (?:RSA )?PRIVATE KEY-----/,
  RsaPublic: /-----BEGIN (?:RSA )?PUBLIC KEY-----/,
  RsaCert: /-----BEGIN CERTIFICATE-----[\s\S]+-----END CERTIFICATE-----/
}

// Compile once per trusted schema. Errors are indexed by RFC 6901 JSON Pointer.
export function compile(schema: Schema) {
  const ajv = new Ajv2020({allErrors:true,strict:false})
  addFormats(ajv)
  const check = ajv.compile(schema)
  return (model: Model): Errors => {
    const errors: Errors = Object.create(null)
    if (!check(model)) for (const e of check.errors ?? []) {
      if (e.keyword === 'const') continue
      const key = e.instancePath + (e.keyword === 'required' ? pointer([e.params.missingProperty]) : '')
      errors[key] ??= e.keyword === 'required' ? '此项必填' : '值不符合配置要求 (' + e.keyword + ')'
    }
    function walk(s:Schema,v:unknown,path:Path) {
      if (v === undefined || v === null) return
      const rule = s['x-ui']?.validate_type
      if (rule && Object.hasOwn(rules,rule) && typeof v === 'string' && !rules[rule].test(v))
        errors[pointer(path)] = (s.title ?? '字段') + '格式不正确'
      if (s.type === 'object') for (const k of keys(s))
        walk(s.properties![k],get(v,[k]),[...path,k])
      if (s.items && Array.isArray(v)) v.forEach((item,i) => walk(s.items!,item,[...path,i]))
    }
    walk(schema,model,[])
    return errors
  }
}
