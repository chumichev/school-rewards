// Форматирование по правилам дизайн-системы: разряды через неразрывный пробел,
// минус — U+2212, десятичная запятая, коэффициенты как ×1,5.
const NB = '\u00a0'
const MINUS = '\u2212'

export function num(n) {
  const s = String(Math.abs(Math.round(n)))
  const g = s.length > 4 ? s.replace(/\B(?=(\d{3})+(?!\d))/g, NB) : s
  return (n < 0 ? MINUS : '') + g
}

export function group(n) {
  const s = String(Math.abs(Math.round(n)))
  return (n < 0 ? MINUS : '') + s.replace(/\B(?=(\d{3})+(?!\d))/g, NB)
}

export function signed(n) {
  if (n > 0) return '+' + group(n)
  if (n < 0) return MINUS + group(-n)
  return '0'
}

export function dec(x, digits = 1) {
  if (x == null || Number.isNaN(x)) return '—'
  return x.toFixed(digits).replace('.', ',')
}

export function short(x) {
  // 1 → "1", 1.5 → "1,5", 1.25 → "1,25"
  return String(+(+x).toFixed(3)).replace('.', ',')
}

export function coef(x) {
  return '×' + short(x)
}

export function delta(x) {
  if (x == null) return ''
  if (Math.abs(x) < 0.05) return '0'
  return (x > 0 ? '+' : MINUS) + dec(Math.abs(x))
}

export function parseCoef(s) {
  const v = parseFloat(String(s).replace(',', '.').replace('×', '').trim())
  return Number.isFinite(v) ? v : NaN
}

const MON = ['янв', 'февр', 'мар', 'апр', 'мая', 'июн', 'июл', 'авг', 'сент', 'окт', 'нояб', 'дек']
const MON_GEN = ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря']
const MON_NOM = ['Январь', 'Февраль', 'Март', 'Апрель', 'Май', 'Июнь', 'Июль', 'Август', 'Сентябрь', 'Октябрь', 'Ноябрь', 'Декабрь']
const WD = ['вс', 'пн', 'вт', 'ср', 'чт', 'пт', 'сб']

export function parse(iso) {
  const [y, m, d] = iso.slice(0, 10).split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d))
}

export function iso(date) {
  return date.toISOString().slice(0, 10)
}

export function addDays(isoDate, n) {
  const d = parse(isoDate)
  d.setUTCDate(d.getUTCDate() + n)
  return iso(d)
}

export function diffDays(a, b) {
  return Math.round((parse(a) - parse(b)) / 86400000)
}

export function dayMonth(isoDate) {
  const d = parse(isoDate)
  return d.getUTCDate() + ' ' + MON[d.getUTCMonth()]
}

export function dayMonthLong(isoDate) {
  const d = parse(isoDate)
  return d.getUTCDate() + ' ' + MON_GEN[d.getUTCMonth()]
}

export function fullDate(isoDate) {
  const d = parse(isoDate)
  return d.getUTCDate() + ' ' + MON[d.getUTCMonth()] + ' ' + d.getUTCFullYear()
}

export function longDate(isoDate) {
  const d = parse(isoDate)
  return d.getUTCDate() + ' ' + MON_GEN[d.getUTCMonth()] + ' ' + d.getUTCFullYear()
}

export function dotDate(isoDate) {
  return isoDate.slice(8, 10) + '.' + isoDate.slice(5, 7) + '.' + isoDate.slice(0, 4)
}

export function weekday(isoDate) {
  return WD[parse(isoDate).getUTCDay()]
}

export function monthName(isoDate) {
  return MON_NOM[parse(isoDate).getUTCMonth()]
}

// «Сегодня», «Вчера, 15 дек», «пн, 14 дек»
export function relDay(isoDate, today) {
  const n = diffDays(today, isoDate)
  if (n === 0) return 'Сегодня'
  if (n === 1) return 'Вчера, ' + dayMonth(isoDate)
  return weekday(isoDate) + ', ' + dayMonth(isoDate)
}

export function relShort(isoDate, today) {
  const n = diffDays(today, isoDate)
  if (n === 0) return 'Сегодня'
  if (n === 1) return 'Вчера'
  return dayMonth(isoDate)
}

export function time(ts) {
  const d = new Date(ts)
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
}

export function localISO(ts) {
  const d = new Date(ts)
  return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0')
}

// «2026–2027» → «2026/27»
export function yearShort(name) {
  const m = /^(\d{4})\D+(\d{4})$/.exec(name || '')
  return m ? m[1] + '/' + m[2].slice(2) : name
}

export function plural(n, one, few, many) {
  const a = Math.abs(n) % 100, b = a % 10
  if (a > 10 && a < 20) return many
  if (b > 1 && b < 5) return few
  if (b === 1) return one
  return many
}

export function bytes(n) {
  if (n >= 1 << 30) return dec(n / (1 << 30)) + ' ГБ'
  if (n >= 1 << 20) return Math.round(n / (1 << 20)) + ' МБ'
  if (n >= 1 << 10) return Math.round(n / (1 << 10)) + ' КБ'
  return n + ' Б'
}

export const gradeWord = { 5: 'пятёрку', 4: 'четвёрку', 3: 'тройку', 2: 'двойку', 1: 'единицу' }
