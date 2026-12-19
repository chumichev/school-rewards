// Тот же расчёт, что на сервере (internal/money): база × K учителя × вес × тип работы × штраф,
// округление до целого «от нуля». Считаем в целых числах (коэффициенты — до 3 знаков).
import { app } from './state.svelte.js'
import { scaleKey } from './grades.js'

function at(versions, date) {
  let best = null
  for (const v of versions || []) if (v.effective_from <= date && (!best || v.effective_from > best.effective_from)) best = v
  return best
}

export function scaleAt(date) {
  return at(app.catalog?.scale_versions, date) || app.catalog?.scale
}

export function weightAt(subjectId, date) {
  const s = app.catalog?.subjects.find((x) => x.id === subjectId)
  return at(s?.versions, date)?.value ?? s?.weight ?? 1
}

export function wtCoefAt(workTypeId, date) {
  const w = app.catalog?.work_types.find((x) => x.id === workTypeId)
  return at(w?.versions, date)?.value ?? w?.coef ?? 1
}

const k = (x) => BigInt(Math.round(x * 1000))

export function compute(value, subjectId, workTypeId, schoolCoef, date) {
  const sc = scaleAt(date)
  if (!sc) return 0
  const base = sc[scaleKey(value)]
  const pen = base < 0 ? sc.penalty_multiplier : 1
  const p = BigInt(base) * k(schoolCoef) * k(weightAt(subjectId, date)) * k(wtCoefAt(workTypeId, date)) * k(pen)
  const D = 1000000000000n
  const abs = p < 0n ? -p : p
  const r = (abs * 2n + D) / (2n * D)
  return Number(p < 0n ? -r : r)
}

export function breakdownParts(value, subjectId, workTypeId, schoolCoef, date) {
  const sc = scaleAt(date)
  const base = sc[scaleKey(value)]
  return { base, weight: weightAt(subjectId, date), wt: wtCoefAt(workTypeId, date), coef: schoolCoef, penalty: base < 0 ? sc.penalty_multiplier : null }
}
