// Значения оценок, как на сервере (internal/analytics): 1–5 — отметки,
// PASS / FAIL — «зачёт» / «не зачёт». Они начисляют деньги, но в средний балл не входят.
export const PASS = 6
export const FAIL = -1
export const MARKS = [5, 4, 3, 2, 1]
export const PASS_FAIL = [PASS, FAIL]

export const isMark = (v) => v >= 1 && v <= 5
export const isPassFail = (v) => v === PASS || v === FAIL

// Ключ суммы в версии шкалы.
export const scaleKey = (v) => (v === PASS ? 'amount_pass' : v === FAIL ? 'amount_fail' : 'amount_' + v)

// «Зачёт» / «Не зачёт» / «5». lower — для середины фразы.
export function gradeWord(v, lower = false) {
  const w = v === PASS ? 'Зачёт' : v === FAIL ? 'Не зачёт' : String(v)
  return lower ? w.toLowerCase() : w
}

// Клавиши ввода (по физической клавише, чтобы работало в любой раскладке): 1–5, З/+ и Н/−.
export function gradeFromKey(e) {
  if (e.key >= '1' && e.key <= '5' && e.key.length === 1) return +e.key
  if (e.code === 'KeyP' || e.code === 'Equal' || e.code === 'NumpadAdd' || e.key === '+') return PASS
  if (e.code === 'KeyY' || e.code === 'Minus' || e.code === 'NumpadSubtract' || e.key === '-' || e.key === '−') return FAIL
  return null
}
