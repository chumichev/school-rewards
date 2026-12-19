// Общее состояние приложения: сессия, справочники, выбранные ребёнок и год, раскладка, тема.
import { lettersOf } from './subjects.js'
import { api, get, setCSRF, setUnauthorizedHandler } from './api.js'
import { signed, group } from './format.js'

export const app = $state({
  ready: false,
  needsSetup: false,
  suggestedYear: null,
  me: null,
  settings: null,
  catalog: null,
  children: [],
  users: [],
  childId: null,
  yearId: null,
  desktop: false,
  theme: localStorage.getItem('theme') || 'system',
  version: 0, // растёт после каждой правки — экраны перезагружают данные
})

export const ui = $state({
  sheet: null, // { kind, ...data } — нижний лист на телефоне / правая панель на десктопе
  toast: null,
  contextOpen: false,
  focusQuick: 0,
})

// ---------- роутер ----------
export const route = $state({ path: location.pathname, query: new URLSearchParams(location.search) })

export function navigate(to, replace = false) {
  if (to === location.pathname + location.search) return
  history[replace ? 'replaceState' : 'pushState']({}, '', to)
  route.path = location.pathname
  route.query = new URLSearchParams(location.search)
  ui.sheet = null
  window.scrollTo(0, 0)
}

addEventListener('popstate', () => {
  route.path = location.pathname
  route.query = new URLSearchParams(location.search)
  ui.sheet = null
})

export function link(node) {
  const click = (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
    const href = node.getAttribute('href')
    if (!href || !href.startsWith('/')) return
    e.preventDefault()
    navigate(href)
  }
  node.addEventListener('click', click)
  return { destroy: () => node.removeEventListener('click', click) }
}

// ---------- раскладка и тема ----------
const mq = matchMedia('(min-width: 1024px)')
app.desktop = mq.matches
mq.addEventListener('change', () => { app.desktop = mq.matches; ui.sheet = null })

const dark = matchMedia('(prefers-color-scheme: dark)')
export function applyTheme() {
  const t = app.theme === 'light' || app.theme === 'dark' ? app.theme : dark.matches ? 'dark' : 'light'
  document.documentElement.setAttribute('data-theme', t)
}
dark.addEventListener('change', applyTheme)
export function setTheme(t) {
  app.theme = t
  if (t === 'system') localStorage.removeItem('theme')
  else localStorage.setItem('theme', t)
  applyTheme()
}

// ---------- тосты ----------
let toastTimer
export function toast(text, undo) {
  clearTimeout(toastTimer)
  ui.toast = { text, undo, id: Date.now() }
  toastTimer = setTimeout(() => { ui.toast = null }, undo ? 5000 : 3000)
}
export function closeToast() { clearTimeout(toastTimer); ui.toast = null }

// ---------- роли ----------
export const isParent = () => app.me && (app.me.role === 'parent' || app.me.role === 'admin')
export const isAdmin = () => app.me?.role === 'admin'
export const isChild = () => app.me?.role === 'child'

// ---------- загрузка ----------
setUnauthorizedHandler(() => {
  if (app.me) { app.me = null; navigate('/login', true) }
})

export async function boot() {
  try {
    const s = await get('/api/setup')
    app.needsSetup = s.needs_setup
    app.suggestedYear = s.suggested_year
    if (!s.needs_setup) {
      try {
        const me = await api('GET', '/api/auth/me', undefined, { allow401: true })
        await signedIn(me)
      } catch { app.me = null }
    }
  } finally {
    app.ready = true
  }
}

export async function signedIn(me) {
  setCSRF(me.csrf_token)
  app.me = me.user
  await reloadCore()
}

export async function reloadCore() {
  const [settings, catalog] = await Promise.all([get('/api/settings'), get('/api/catalog')])
  app.settings = settings
  app.catalog = catalog
  if (app.me.role === 'child') {
    app.children = [app.me]
  } else {
    app.children = await get('/api/children')
    if (isParent() || app.me.role === 'observer') {
      try { app.users = await get('/api/users') } catch { app.users = [] }
    }
  }
  const saved = +localStorage.getItem('childId')
  app.childId = app.children.find((c) => c.id === saved)?.id ?? app.children[0]?.id ?? null
  const savedYear = +sessionStorage.getItem('yearId')
  app.yearId = catalog.years.find((y) => y.id === savedYear)?.id ?? currentYearId()
}

export async function reloadCatalog() {
  app.catalog = await get('/api/catalog')
  app.version++
}

export function bump() { app.version++ }

export function setChild(id) {
  app.childId = id
  localStorage.setItem('childId', id)
}

export function setYear(id) {
  app.yearId = id
  sessionStorage.setItem('yearId', id)
}

// ---------- справочники ----------
export function today() { return app.catalog?.today || new Date().toISOString().slice(0, 10) }

export function currentYearId() {
  const t = today()
  const ys = app.catalog?.years || []
  const y = ys.find((y) => y.start_date <= t && t <= y.end_date)
  if (y) return y.id
  const past = ys.filter((y) => y.end_date < t).sort((a, b) => (a.end_date < b.end_date ? 1 : -1))
  return past[0]?.id ?? ys[0]?.id ?? null
}

export const year = () => app.catalog?.years.find((y) => y.id === app.yearId) || null
export const isArchive = () => {
  const y = year()
  return !!y && y.end_date < today() && y.id !== currentYearId()
}
export const child = () => app.children.find((c) => c.id === app.childId) || null
export const subject = (id) => app.catalog?.subjects.find((s) => s.id === id)
export const workType = (id) => app.catalog?.work_types.find((w) => w.id === id)
export const userName = (id) => app.users.find((u) => u.id === id)?.name || (app.me?.id === id ? app.me.name : '—')

export function currentPeriod() {
  const y = year()
  if (!y) return null
  const t = today()
  return y.periods.find((p) => p.start_date <= t && t <= p.end_date) || null
}

// Метка предмета на плитке: первая буква, при совпадении — две.
export function subjectMark(id) {
  const s = (app.catalog?.subjects || []).find((x) => x.id === id)
  return s ? subjectLetters(s.name, id) : '?'
}

// subjectLetters — буквы метки для названия: одна, или две, если раньше в списке есть предмет на ту же букву.
// id — сам предмет (null для нового, он встанет в конец списка).
export function subjectLetters(name, id = null) {
  const subs = app.catalog?.subjects || []
  const self = subs.find((x) => x.id === id)
  const order = self ? self.sort_order : Infinity
  const one = name.trim()[0]?.toUpperCase() || '?'
  const clash = subs.some((x) => x.id !== id && !x.archived && x.name.trim()[0]?.toUpperCase() === one && x.sort_order < order)
  return lettersOf(name, clash)
}

// Цвет аватара ребёнка — по кругу из пар токенов.
const AV = [['--grade-4-soft', '--grade-4-ink'], ['--brand-soft', '--brand-strong'], ['--coin-soft', '--coin-ink'], ['--grade-2-soft', '--grade-2-ink'], ['--grade-5-soft', '--grade-5-ink']]
export function avatarStyle(id) {
  const i = Math.max(0, app.children.findIndex((c) => c.id === id))
  const [bg, fg] = AV[i % AV.length]
  return `background:var(${bg});color:var(${fg})`
}

// Сумма с валютой: «+150 ⭐», «−2 000 ⭐» (или «₽ 150», если валюта впереди).
export function money(n, sign = false) {
  const v = sign ? signed(n) : group(n)
  const c = app.settings?.currency ?? ''
  if (!c) return v
  return app.settings?.currency_position === 'before' ? c + '\u00a0' + v : v + '\u00a0' + c
}
