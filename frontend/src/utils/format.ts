const DATE_TIME_PATTERN = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})$/
const PRICE_PATTERN = /^\d+(?:\.\d+)?$/
const WEEKDAY_LABELS = ['日', '一', '二', '三', '四', '五', '六'] as const
const DAYS_IN_MONTH = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]

interface DateTimeParts {
  month: string
  day: string
  hour: string
  minute: string
  weekday: string
}

function isLeapYear(year: number): boolean {
  return year % 400 === 0 || (year % 4 === 0 && year % 100 !== 0)
}

function isValidDateTime(
  year: number,
  month: number,
  day: number,
  hour: number,
  minute: number,
  second: number
): boolean {
  if (
    month < 1 ||
    month > 12 ||
    hour < 0 ||
    hour > 23 ||
    minute < 0 ||
    minute > 59 ||
    second < 0 ||
    second > 59
  ) {
    return false
  }

  const baseDays = DAYS_IN_MONTH[month - 1]
  if (baseDays === undefined) return false

  const maxDay = month === 2 && isLeapYear(year) ? 29 : baseDays
  return day >= 1 && day <= maxDay
}

function parseDateTime(value: string): DateTimeParts | null {
  const matched = DATE_TIME_PATTERN.exec(value)
  if (!matched) return null

  const yearText = matched[1]
  const monthText = matched[2]
  const dayText = matched[3]
  const hourText = matched[4]
  const minuteText = matched[5]
  const secondText = matched[6]
  if (
    !yearText ||
    !monthText ||
    !dayText ||
    !hourText ||
    !minuteText ||
    !secondText
  ) {
    return null
  }

  const year = Number(yearText)
  const month = Number(monthText)
  const day = Number(dayText)
  const hour = Number(hourText)
  const minute = Number(minuteText)
  const second = Number(secondText)
  if (!isValidDateTime(year, month, day, hour, minute, second)) return null

  // 使用 UTC 日期计算星期，避免运行环境本地时区影响结果
  const utcDate = new Date(Date.UTC(year, month - 1, day))
  utcDate.setUTCFullYear(year)
  const weekday = WEEKDAY_LABELS[utcDate.getUTCDay()]
  if (!weekday) return null

  return { month: monthText, day: dayText, hour: hourText, minute: minuteText, weekday }
}

/**
 * formatShowTime 将演出时间字符串格式化为 `MM-DD 周X HH:mm`。
 * 输入为空或无法解析时返回空串。
 */
export function formatShowTime(value: string): string {
  const parts = parseDateTime(value)
  if (!parts) return ''

  return `${parts.month}-${parts.day} 周${parts.weekday} ${parts.hour}:${parts.minute}`
}

/**
 * formatSaleStartTime 将开售时间字符串格式化为 `MM-DD 周X`。
 * 输入为空或无法解析时返回空串。
 */
export function formatSaleStartTime(value: string): string {
  const parts = parseDateTime(value)
  if (!parts) return ''

  return `${parts.month}-${parts.day} 周${parts.weekday}`
}

/**
 * formatPrice 将十进制价格字符串补齐为两位小数展示，不做浮点运算。
 * 输入为空或格式非法时返回空串。
 */
export function formatPrice(value: string): string {
  if (!PRICE_PATTERN.test(value)) return ''

  const decimalIndex = value.indexOf('.')
  if (decimalIndex === -1) return `${value}.00`

  const fractionLength = value.length - decimalIndex - 1
  if (fractionLength === 1) return `${value}0`

  return value
}

/**
 * formatPriceInteger 取十进制价格字符串的整数部分展示，不做浮点运算与四舍五入。
 * 输入为空或格式非法时返回空串。
 */
export function formatPriceInteger(value: string): string {
  if (!PRICE_PATTERN.test(value)) return ''

  const decimalIndex = value.indexOf('.')
  return decimalIndex === -1 ? value : value.slice(0, decimalIndex)
}

/**
 * formatCountdown 按 UTC+8 绝对时刻计算支付剩余时间，输出 mm:ss。
 * now 为毫秒时间戳；输入非法返回空串，已过期返回 00:00。
 */
export function formatCountdown(deadline: string, now: number): string {
  const matched = DATE_TIME_PATTERN.exec(deadline)
  if (!matched) return ''

  const [, yearText, monthText, dayText, hourText, minuteText, secondText] = matched
  if (!yearText || !monthText || !dayText || !hourText || !minuteText || !secondText) return ''

  const year = Number(yearText)
  const month = Number(monthText)
  const day = Number(dayText)
  const hour = Number(hourText)
  const minute = Number(minuteText)
  const second = Number(secondText)
  if (!isValidDateTime(year, month, day, hour, minute, second)) return ''

  const deadlineMs = Date.parse(
    `${yearText}-${monthText}-${dayText}T${hourText}:${minuteText}:${secondText}+08:00`,
  )
  if (Number.isNaN(deadlineMs)) return ''

  const remainingSeconds = Math.max(0, Math.floor((deadlineMs - now) / 1000))
  const minutes = Math.floor(remainingSeconds / 60)
  const seconds = remainingSeconds % 60
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`
}

/** formatSeatNo 将排号与列号拼接为座位文案，列号不足两位时左侧补零 */
export function formatSeatNo(rowNo: number, colNo: number): string {
  return `${rowNo} 排 ${String(colNo).padStart(2, '0')} 号`
}
