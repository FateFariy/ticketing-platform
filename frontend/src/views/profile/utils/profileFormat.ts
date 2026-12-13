/** 证件类型枚举对应的中文名 */
const ID_TYPE_LABELS: Record<number, string> = {
  1: '身份证',
  2: '港澳台居民居住证',
  3: '港澳居民来往内地通行证',
  4: '台湾居民来往大陆通行证',
  5: '护照',
  6: '外国人永久居住证',
}

/** 订单状态对应的中文名，沿用订单页口径 */
const ORDER_STATUS_LABELS: Record<number, string> = {
  0: '待支付',
  1: '已支付',
  2: '已取消',
  3: '已退款',
}

/** 性别枚举对应的中文名 */
const GENDER_LABELS: Record<number, string> = {
  1: '男',
  2: '女',
}

/**
 * maskValue 对号码脱敏：已含星号的值视为服务端已脱敏，原样返回；
 * 足够长时保留前 3 位与后 4 位，中间以星号替换，短值一律返回星号。
 */
function maskValue(value: string): string {
  if (!value) return ''
  if (value.includes('*')) return value
  if (value.length <= 7) return '****'
  return `${value.slice(0, 3)}****${value.slice(-4)}`
}

/** 证件号码脱敏展示 */
export function maskIdNumber(value: string): string {
  return maskValue(value)
}

/** 手机号脱敏展示 */
export function maskMobile(value: string): string {
  return maskValue(value)
}

/** 证件号码格式校验：去首尾空格后 6 至 20 位且仅含字母或数字 */
export function isValidIdNumber(value: string): boolean {
  return /^[A-Za-z0-9]{6,20}$/.test(value.trim())
}

/** 证件类型中文名，未知类型返回空串 */
export function idTypeLabel(idType: number): string {
  return ID_TYPE_LABELS[idType] ?? ''
}

/** 证件类型可选项，供新增购票人表单使用 */
export const ID_TYPE_OPTIONS: ReadonlyArray<{ value: number; label: string }> = Object.entries(
  ID_TYPE_LABELS,
).map(([value, label]) => ({ value: Number(value), label }))

/** 订单状态中文名，未知状态返回空串 */
export function orderStatusLabel(status: number): string {
  return ORDER_STATUS_LABELS[status] ?? ''
}

/** 性别中文名，未知值返回空串 */
export function genderLabel(gender: number): string {
  return GENDER_LABELS[gender] ?? ''
}
