// Данные для детского интерфейса: баланс, оценки, предметы с подсказками.
import { get, qs } from './api.js'
import { loadGrades, loadBalance, average, weekStart } from './data.js'
import { addDays, dec } from './format.js'
import { PASS, FAIL, isPassFail } from './grades.js'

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
    // Зачёты: «пока не зачёт», если последняя такая работа не сдана (оценки идут от новых к старым).
    const lastPF = sg.find((g) => isPassFail(g.value))
    const pass = s.distribution.pass || 0, pf = pass + (s.distribution.fail || 0)
    const failing = lastPF?.value === FAIL
    return { id: s.subject_id, avg: s.average, count: s.count, trend, attention: att.get(s.subject_id) || null, pass, pf, failing, pull: !!att.get(s.subject_id) || failing }
  })
  return { grades, balance, week, weekSum: week.reduce((a, g) => a + g.amount, 0), subjects }
}

// Чип предмета у ребёнка: средний балл, а если цифр нет — зачёт или не зачёт.
export function subjectChip(s) {
  if (s.avg != null) return { value: s.avg, text: dec(s.avg) }
  return { value: s.failing ? FAIL : PASS, text: null }
}

// Подпись к предмету только с зачётами: «Зачёт 3 из 3» или мягкое «Пока не зачёт».
export const passText = (s) => (s.failing ? 'Пока не зачёт' : `Зачёт ${s.pass} из ${s.pf}`)
