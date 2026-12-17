<script>
  // «Ввод за неделю» (десктоп): предметы × учебные дни, ввод с клавиатуры.
  import Icon from '../components/Icon.svelte'
  import Kbd from '../components/Kbd.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import DesktopShell from '../components/DesktopShell.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import { app, today, year, toast, bump, isParent, isArchive, workType, subjectMark } from '../lib/state.svelte.js'
  import { get, post, del } from '../lib/api.js'
  import { loadGrades, weekStart } from '../lib/data.js'
  import { addDays, weekday, parse, coef as fmtCoef, short, signed, longDate } from '../lib/format.js'

  const MON = ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря']
  const y = $derived(year())
  const anchor = $derived(y ? (today() < y.end_date ? (today() > y.start_date ? today() : y.start_date) : y.end_date) : today())
  let start = $state(null)
  $effect(() => { void app.yearId; start = weekStart(anchor); active = { r: 0, c: Math.min(5, (new Date(anchor + 'T00:00:00Z').getUTCDay() + 6) % 7) } })

  const days = $derived(start ? [0, 1, 2, 3, 4, 5].map((i) => addDays(start, i)) : [])
  let grades = $state([])
  let allowed = $state(null)
  let active = $state({ r: 0, c: 0 })
  let pending = $state(null) // { value } — Shift+цифра: выбор типа работы
  let pendWT = $state(null)
  let pendCoef = $state(1)
  let busy = $state(false)
  let gridEl = $state()

  $effect(() => {
    void app.version
    const c = app.childId
    if (!c || !start) return
    loadGrades(c, app.yearId, { from: start, to: addDays(start, 6) }).then((g) => (grades = g))
  })
  $effect(() => {
    const c = app.childId, yid = app.yearId
    if (!c || !yid) return
    get(`/api/children/${c}/years/${yid}/subjects`).then((r) => (allowed = r.subject_ids)).catch(() => (allowed = []))
  })

  const subjects = $derived.by(() => {
    let list = (app.catalog?.subjects || []).filter((s) => !s.archived)
    if (allowed && allowed.length) list = list.filter((s) => allowed.includes(s.id))
    return [...list].sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name, 'ru'))
  })
  const cell = (sid, d) => grades.filter((g) => g.subject_id === sid && g.grade_date === d).sort((a, b) => a.id - b.id)
  const rowSum = (sid) => grades.filter((g) => g.subject_id === sid).reduce((s, g) => s + g.amount, 0)
  const rowHas = (sid) => grades.some((g) => g.subject_id === sid)
  const daySum = (d) => grades.filter((g) => g.grade_date === d).reduce((s, g) => s + g.amount, 0)
  const total = $derived(grades.reduce((s, g) => s + g.amount, 0))

  const label = $derived.by(() => {
    if (!start) return ''
    const a = parse(start), b = parse(addDays(start, 5))
    const sameM = a.getUTCMonth() === b.getUTCMonth()
    return `${a.getUTCDate()}${sameM ? '' : ' ' + MON[a.getUTCMonth()]} – ${b.getUTCDate()} ${MON[b.getUTCMonth()]} ${b.getUTCFullYear()}`
  })
  const quarter = $derived(y?.periods.find((p) => start && p.start_date <= addDays(start, 5) && start <= p.end_date))
  const editable = $derived(isParent() && !isArchive())
  const defaultWT = $derived(app.catalog.work_types.find((w) => w.is_default && !w.archived)?.id)

  function move(dr, dc) {
    active = { r: Math.max(0, Math.min(subjects.length - 1, active.r + dr)), c: Math.max(0, Math.min(5, active.c + dc)) }
  }
  function shiftWeek(n) { start = addDays(start, 7 * n) }

  async function add(value, workTypeId = defaultWT, schoolCoef = 1) {
    const s = subjects[active.r], d = days[active.c]
    if (!s || !d || busy) return
    if (d > today()) { toast('Этот день ещё не наступил'); return }
    busy = true
    try {
      const g = await post('/api/grades', { child_id: app.childId, subject_id: s.id, work_type_id: workTypeId, value, school_coef: schoolCoef, grade_date: d })
      grades = [...grades, g]
      toast(`${s.name}, ${weekday(d)} ${parse(d).getUTCDate()}: ${value} → ${signed(g.amount)} ${app.settings.currency}`, async () => { await del(`/api/grades/${g.id}`); grades = grades.filter((x) => x.id !== g.id); bump() })
    } catch (e) {
      toast(e.message)
    } finally {
      busy = false
    }
  }
  async function removeLast() {
    const s = subjects[active.r], d = days[active.c]
    const list = cell(s.id, d)
    const g = list[list.length - 1]
    if (!g) return
    if (!g.editable) { toast('Оценка закрыта для правок: прошло 14 дней'); return }
    try {
      await del(`/api/grades/${g.id}`)
      grades = grades.filter((x) => x.id !== g.id)
      const snap = { child_id: g.child_id, subject_id: g.subject_id, work_type_id: g.work_type_id, value: g.value, school_coef: g.school_coef, grade_date: g.grade_date }
      toast('Оценка убрана', async () => { const n = await post('/api/grades', snap); grades = [...grades, n] })
    } catch (e) { toast(e.message) }
  }

  function key(e) {
    if (pending) {
      if (e.key === 'Escape') { pending = null; e.preventDefault() }
      else if (e.key === 'Enter') { confirmPending(); e.preventDefault() }
      return
    }
    const tag = e.target?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || e.ctrlKey || e.metaKey || e.altKey) return
    const digit = /^Digit([1-5])$/.exec(e.code)
    if (e.key === 'ArrowLeft') move(0, -1)
    else if (e.key === 'ArrowRight') move(0, 1)
    else if (e.key === 'ArrowUp') move(-1, 0)
    else if (e.key === 'ArrowDown') move(1, 0)
    else if (e.key === 'PageUp') shiftWeek(-1)
    else if (e.key === 'PageDown') shiftWeek(1)
    else if (digit && editable) {
      if (e.shiftKey) { pending = { value: +digit[1] }; pendWT = defaultWT; pendCoef = 1 }
      else add(+digit[1])
    } else if (e.key === 'Backspace' && editable) removeLast()
    else return
    e.preventDefault()
  }
  function confirmPending() {
    const v = pending.value
    pending = null
    add(v, pendWT, pendCoef)
  }
  function jumpQuarter(p) {
    const t = today()
    start = weekStart(p.start_date <= t && t <= p.end_date ? t : p.start_date)
  }
  const isToday = (d) => d === today()
</script>

<svelte:window onkeydown={(e) => app.desktop && key(e)} />

{#if !app.desktop}
  <MobileShell title="Ввод за неделю" back="/more">
    <div class="z-card empty">Таблица недели удобна на компьютере: откройте Зачётку в браузере на ноутбуке. На телефоне оценки добавляются кнопкой «+».</div>
  </MobileShell>
{:else}
  <DesktopShell>
    <div class="z-pagehead">
      <h1>Ввод за неделю</h1>
      <div style="display:flex;align-items:center;gap:4px">
        <button class="z-iconbtn" aria-label="Предыдущая неделя" onclick={() => shiftWeek(-1)}><Icon name="chevron-left" /></button>
        <span style="font:600 16px/24px var(--font-sans);min-width:200px;text-align:center">{label}</span>
        <button class="z-iconbtn" aria-label="Следующая неделя" onclick={() => shiftWeek(1)}><Icon name="chevron-right" /></button>
      </div>
      {#if y?.periods.length}
        <div class="z-chips">{#each y.periods as p (p.id)}<button class="z-chip" aria-pressed={quarter?.id === p.id} onclick={() => jumpQuarter(p)}>{p.name}</button>{/each}</div>
      {/if}
    </div>
    <div class="week-wrap">
      <div class="z-week" bind:this={gridEl} role="grid" aria-label="Оценки за неделю" style="grid-template-columns:220px repeat(6,minmax(0,1fr)) 120px">
        <div class="z-week__h" role="columnheader">Предмет</div>
        {#each days as d}<div class="z-week__h {isToday(d) ? 'is-today' : ''}" role="columnheader">{weekday(d)} {parse(d).getUTCDate()}{isToday(d) ? ' · сегодня' : ''}</div>{/each}
        <div class="z-week__h" role="columnheader" style="justify-content:flex-end">Итого</div>
        {#each subjects as s, r (s.id)}
          <div style="font-weight:500" role="rowheader">{s.name}</div>
          {#each days as d, c}
            {@const list = cell(s.id, d)}
            <button class="z-week__cell {active.r === r && active.c === c ? 'is-active' : ''}" style={d > today() ? 'background:var(--bg)' : ''} aria-label="{s.name}, {weekday(d)} {parse(d).getUTCDate()}" onclick={() => (active = { r, c })}>
              {#each list as g (g.id)}<span title="{g.work_type_name}{g.school_coef !== 1 ? ' · ' + fmtCoef(g.school_coef) : ''} · {signed(g.amount)}"><GradeChip value={g.value} /></span>{/each}
              {#if active.r === r && active.c === c && editable && d <= today()}<span class="z-kbd" style="margin-left:auto">1–5</span>{/if}
              {#if list.length && !list[list.length - 1].editable}<Icon name="lock" size={14} style="color:var(--ink-muted);margin-left:auto" label="Правки закрыты" />{/if}
            </button>
          {/each}
          <div class="z-week__sum">{#if rowHas(s.id)}<Amount n={rowSum(s.id)} />{:else}<span class="z-caption">—</span>{/if}</div>
        {/each}
        <div style="font-weight:600">Итого за неделю</div>
        {#each days as d}<div class="z-week__sum" style="justify-content:flex-start">{#if grades.some((g) => g.grade_date === d)}<span class="z-caption" style="color:{daySum(d) > 0 ? 'var(--plus)' : daySum(d) < 0 ? 'var(--minus)' : 'var(--ink-muted)'}">{signed(daySum(d))}</span>{/if}</div>{/each}
        <div class="z-week__sum">{#if grades.length}<Amount n={total} style="font-weight:700" />{:else}<span class="z-caption">—</span>{/if}</div>
      </div>
    </div>
    {#if pending}
      <div class="z-card" style="display:flex;flex-direction:column;gap:12px" role="dialog" aria-label="Тип работы">
        <div style="display:flex;align-items:center;gap:12px"><GradeChip value={pending.value} /><span class="z-heading" style="flex:1">{subjects[active.r]?.name}, {weekday(days[active.c])} {parse(days[active.c]).getUTCDate()}: выберите тип работы</span><span class="z-caption"><Kbd>Enter</Kbd> сохранить · <Kbd>Esc</Kbd> отмена</span></div>
        <div class="z-chips">{#each app.catalog.work_types.filter((w) => !w.archived) as w (w.id)}<button class="z-chip" style="min-height:36px" aria-pressed={pendWT === w.id} onclick={() => (pendWT = w.id)}>{w.name}{#if w.coef !== 1}<small>{fmtCoef(w.coef)}</small>{/if}</button>{/each}</div>
        <div class="z-chips"><span class="z-label" style="align-self:center;margin-right:8px">Коэф. учителя</span>{#each [1, 1.5, 2] as c}<button class="z-chip" style="min-height:36px" aria-pressed={pendCoef === c} onclick={() => (pendCoef = c)}>{fmtCoef(c)}</button>{/each}</div>
        <div><button class="z-btn z-btn--primary" onclick={confirmPending}>Поставить {pending.value}</button></div>
      </div>
    {/if}
    <div style="display:grid;grid-template-columns:minmax(0,1fr) 420px;gap:20px;align-items:start">
      <div class="z-card" style="display:flex;flex-wrap:wrap;gap:10px 20px;align-items:center">
        <span class="z-heading" style="width:100%">Как заполнять</span>
        <span class="z-caption" style="display:flex;gap:6px;align-items:center;color:var(--ink)"><Kbd>←</Kbd><Kbd>→</Kbd><Kbd>↑</Kbd><Kbd>↓</Kbd> перейти</span>
        <span class="z-caption" style="display:flex;gap:6px;align-items:center;color:var(--ink)"><Kbd>1</Kbd>–<Kbd>5</Kbd> поставить «текущую»</span>
        <span class="z-caption" style="display:flex;gap:6px;align-items:center;color:var(--ink)"><Kbd>Shift</Kbd>+<Kbd>1–5</Kbd> выбрать тип работы</span>
        <span class="z-caption" style="display:flex;gap:6px;align-items:center;color:var(--ink)"><Kbd>Backspace</Kbd> убрать последнюю</span>
        <span class="z-caption" style="display:flex;gap:6px;align-items:center;color:var(--ink)"><Kbd>PgUp</Kbd><Kbd>PgDn</Kbd> соседняя неделя</span>
      </div>
      <div class="z-notice z-notice--info"><Icon name="info" /><span>Суммы считаются по шкале и весам, которые действовали в эти даты. Оценки, внесённые больше 14 дней назад, в таблице закрыты.</span></div>
    </div>
  </DesktopShell>
{/if}
