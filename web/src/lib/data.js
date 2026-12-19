// Загрузка данных выбранного ребёнка за выбранный год.
import { get, qs } from './api.js'
import { isMark } from './grades.js'

export async function loadGrades(childId, yearId, extra = {}) {
  const r = await get(`/api/children/${childId}/grades` + qs({ year_id: yearId, limit: 1000, ...extra }))
  return r.items
}

export async function loadPayouts(childId, yearId) {
  return get(`/api/children/${childId}/payouts` + qs({ year_id: yearId }))
}

export async function loadBalance(childId, yearId) {
  return get(`/api/children/${childId}/balance` + qs({ year_id: yearId }))
}

// Средний балл как на сервере: Σ(оценка × K) / ΣK, без итоговых, зачётов и не зачётов.
export function average(grades) {
  let s = 0, w = 0
  for (const g of grades) if (!g.is_final && isMark(g.value)) { s += g.value * g.school_coef; w += g.school_coef }
  return w ? s / w : null
}

export function weekStart(isoDate) {
  const d = new Date(isoDate + 'T00:00:00Z')
  const wd = (d.getUTCDay() + 6) % 7
  d.setUTCDate(d.getUTCDate() - wd)
  return d.toISOString().slice(0, 10)
}
