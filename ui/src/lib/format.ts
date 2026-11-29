// Number, size and time formatting, using the interface language for separators and units.

export function bytes(value: number, locale: string): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: unit === 0 ? 0 : 1 }).format(size)} ${units[unit]}`
}

/** Network and disk throughput in bits or bytes per second. */
export function rate(bytesPerSecond: number, locale: string): string {
  return `${bytes(bytesPerSecond, locale)}/s`
}

export function percent(value: number | undefined, locale: string): string {
  if (value === undefined || Number.isNaN(value)) return '—'
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(value)}%`
}

export function number(value: number, locale: string): string {
  return new Intl.NumberFormat(locale).format(value)
}

/** Absolute date and time; "—" for empty or zero values (Go's zero time). */
export function dateTime(value: string | undefined, locale: string): string {
  if (!value || value.startsWith('0001-')) return '—'
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'medium' }).format(new Date(value))
}

/** "2 minutes ago" style text. */
export function relative(value: string | undefined, locale: string, now = Date.now()): string {
  if (!value || value.startsWith('0001-')) return '—'
  const seconds = Math.round((new Date(value).getTime() - now) / 1000)
  const formatter = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  const abs = Math.abs(seconds)
  if (abs < 60) return formatter.format(seconds, 'second')
  if (abs < 3600) return formatter.format(Math.round(seconds / 60), 'minute')
  if (abs < 86400) return formatter.format(Math.round(seconds / 3600), 'hour')
  return formatter.format(Math.round(seconds / 86400), 'day')
}

/** Uptime as "12 d 4 h" or "3 h 20 min". */
export function duration(totalSeconds: number, labels: { d: string, h: string, m: string }): string {
  const days = Math.floor(totalSeconds / 86400)
  const hours = Math.floor((totalSeconds % 86400) / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  if (days > 0) return `${days} ${labels.d} ${hours} ${labels.h}`
  if (hours > 0) return `${hours} ${labels.h} ${minutes} ${labels.m}`
  return `${minutes} ${labels.m}`
}
