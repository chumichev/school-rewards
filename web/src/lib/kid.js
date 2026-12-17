// Данные для детского интерфейса: баланс, оценки, предметы с подсказками.
import { get, qs } from './api.js'
import { loadGrades, loadBalance, average, weekStart } from './data.js'
import { addDays } from './format.js'

export async function loadKid(childId, yearId, today) {
  const [grades, balance, summary, attention] = await Promise.all([
    loadGrades(childId, yearId),
    loadBalance(childId, yearId),
    get(`/api/children/${childId}/analytics/summary` + qs({ year_id: yearId })),
    get(`/api/children/${childId}/analytics/attention`).catch(() => ({ subjects: [] })),
  ])
  const ws = weekStart(today)
  const week = grades.filter((g) => g.grade_date >= ws)
  const att = new Map(attention.subjects.map((a) => [a.subject_id, a]))
  const subjects = summary.summary.subjects.filter((s) => s.count > 0).map((s) => {
    const sg = grades.filter((g) => g.subject_id === s.subject_id)
    const recent = average(sg.filter((g) => g.grade_date > addDays(today, -14)))
    const prev = average(sg.filter((g) => g.grade_date <= addDays(today, -14) && g.grade_date > addDays(today, -28)))
    const trend = recent != null && prev != null ? recent - prev : null
    return { id: s.subject_id, avg: s.average, count: s.count, trend, attention: att.get(s.subject_id) || null }
  })
  return { grades, balance, week, weekSum: week.reduce((a, g) => a + g.amount, 0), subjects }
}
