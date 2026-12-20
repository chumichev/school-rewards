<script>
  // Ввод и правка оценки: предмет → оценка (под цифрой — сумма) → сохранить.
  // Дата, тип работы и коэффициент учителя стоят по умолчанию.
  import { app, today, toast, bump, money } from '../lib/state.svelte.js'
  import SubjectMark from './SubjectMark.svelte'
  import { post, put, del, get } from '../lib/api.js'
  import { compute, breakdownParts } from '../lib/money.js'
  import { MARKS, PASS, FAIL, gradeFromKey, gradeWord, isPassFail } from '../lib/grades.js'
  import Icon from './Icon.svelte'
  import Select from './Select.svelte'
  import Menu from './Menu.svelte'
  import { loadGrades } from '../lib/data.js'
  import { addDays, short, coef as fmtCoef, signed, dayMonth, parseCoef } from '../lib/format.js'

  let { grade = null, childId, onsaved = () => {}, preset = {} } = $props()
  const desk = $derived(app.desktop)

  const t = today()
  const yest = addDays(t, -1)
  const defaultWT = app.catalog.work_types.find((w) => w.is_default && !w.archived)?.id ?? app.catalog.work_types[0]?.id

  let subjectId = $state(grade?.subject_id ?? preset.subjectId ?? (+localStorage.getItem('lastSubject') || null))
  let value = $state(grade?.value ?? preset.value ?? null)
  let workTypeId = $state(grade?.work_type_id ?? preset.workTypeId ?? defaultWT)
  let date = $state(grade?.grade_date ?? preset.date ?? t)
  let schoolCoef = $state(grade?.school_coef ?? 1)
  let more = $state(app.desktop || !!grade || (preset.date && preset.date !== t))
  let pickDate = $state(!!grade && grade.grade_date !== t && grade.grade_date !== yest)
  let customCoef = $state(![1, 1.5, 2].includes(grade?.school_coef ?? 1))
  let coefText = $state(short(grade?.school_coef ?? 1))
  let showAll = $state(false)
  let allowed = $state(null)
  let freq = $state({})
  let allOpen = $state(false)
  let moreBtn = $state(null)
  let subjGrid = $state(null)
  let subjQuery = $state('')
  let subjItems = $state([])
  let dateInput = $state(null)
  let saving = $state(false)
  let error = $state('')

  $effect(() => {
    const y = app.yearId
    if (!childId || !y) return
    get(`/api/children/${childId}/years/${y}/subjects`).then((r) => (allowed = r.subject_ids)).catch(() => (allowed = []))
  })

  // Частые предметы ребёнка: по числу оценок за последние 30 дней.
  $effect(() => {
    const y = app.yearId
    if (!desk || !childId || !y) return
    const from = addDays(t, -30)
    loadGrades(childId, y).then((gs) => {
      const m = {}
      for (const g of gs) if (g.grade_date >= from) m[g.subject_id] = (m[g.subject_id] || 0) + 1
      freq = m
    }).catch(() => (freq = {}))
  })

  const subjects = $derived.by(() => {
    let list = app.catalog.subjects.filter((s) => !s.archived || s.id === subjectId)
    if (allowed && allowed.length) list = list.filter((s) => allowed.includes(s.id) || s.id === subjectId)
    return [...list].sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name, 'ru'))
  })
  const LIMIT = 5
  const visible = $derived.by(() => {
    if (showAll || subjects.length <= LIMIT + 1) return subjects
    const head = subjects.slice(0, LIMIT)
    const sel = subjects.find((s) => s.id === subjectId)
    if (sel && !head.includes(sel)) head[LIMIT - 1] = sel
    return head
  })
  const COMPACT = 7
  const compact = $derived.by(() => {
    if (subjects.length <= COMPACT + 1) return subjects
    const ranked = [...subjects].sort((a, b) => (freq[b.id] || 0) - (freq[a.id] || 0) || a.name.localeCompare(b.name, 'ru'))
    // нет оценок за 30 дней — первые по порядку справочника
    const head = (Object.keys(freq).length ? ranked : subjects).slice(0, COMPACT)
    const sel = subjects.find((x) => x.id === subjectId)
    if (sel && !head.includes(sel)) head[COMPACT - 1] = sel
    return head
  })
  const found = $derived(subjects.filter((x) => x.name.toLowerCase().includes(subjQuery.trim().toLowerCase())))
  function pickSubject(id) { subjectId = id; allOpen = false; subjQuery = ''; moreBtn?.focus() }
  function subjKey(e) {
    const i = subjItems.indexOf(document.activeElement)
    if (e.key === 'ArrowDown') { e.preventDefault(); subjItems[Math.min(subjItems.length - 1, i + 1)]?.focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); i <= 0 ? document.getElementById('qf-subj-search')?.focus() : subjItems[i - 1]?.focus() }
    else if (e.key === 'Enter' && i < 0 && found.length) { e.preventDefault(); pickSubject(found[0].id) }
  }
  const coefOpts = [{ id: 1, label: '×1' }, { id: 1.5, label: '×1,5' }, { id: 2, label: '×2' }, { id: 'custom', label: 'Другой…' }]
  const wtOpts = $derived(workTypes.map((w) => ({ id: w.id, label: w.name, small: w.coef !== 1 ? fmtCoef(w.coef) : '' })))
  function pickCoef(id) { if (id === 'custom') { customCoef = true } else setCoef(id) }
  function openDate() { pickDate = true; try { dateInput?.showPicker() } catch { dateInput?.focus() } }
  const workTypes = $derived(app.catalog.work_types.filter((w) => !w.archived || w.id === workTypeId).sort((a, b) => a.sort_order - b.sort_order))
  const wtOf = (id) => app.catalog.work_types.find((w) => w.id === id)

  $effect(() => {
    if (!subjects.length) return
    if (!subjectId || !subjects.some((s) => s.id === subjectId)) subjectId = subjects[0].id
  })

  const coefNum = $derived(customCoef ? parseCoef(coefText) : schoolCoef)
  const coefOK = $derived(Number.isFinite(coefNum) && coefNum > 0 && coefNum <= 1000)
  const amt = (v) => (subjectId && coefOK ? compute(v, subjectId, workTypeId, coefNum, date) : null)
  const total = $derived(value != null ? amt(value) : null)

  const formula = $derived.by(() => {
    if (value == null || !subjectId || !coefOK) return value != null ? 'Выберите предмет' : 'Выберите оценку'
    const p = breakdownParts(value, subjectId, workTypeId, coefNum, date)
    const parts = [(isPassFail(value) ? gradeWord(value, true) + ' ' : '') + String(p.base).replace('-', '−')]
    if (p.weight !== 1) parts.push('вес ' + short(p.weight))
    if (p.wt !== 1) parts.push('работа ' + short(p.wt))
    if (coefNum !== 1) parts.push('учитель ' + short(coefNum))
    if (p.penalty) parts.push('штраф ' + short(p.penalty))
    return parts.join(' × ')
  })

  const dateLabel = $derived(date === t ? 'Сегодня' : date === yest ? 'Вчера' : dayMonth(date))
  const canSave = $derived(!!subjectId && value != null && coefOK && !saving && date <= t)

  function setDate(kind) {
    if (kind === 'today') { date = t; pickDate = false }
    else if (kind === 'yest') { date = yest; pickDate = false }
    else pickDate = true
  }
  function setCoef(c) { customCoef = false; schoolCoef = c; coefText = short(c) }

  async function save() {
    if (!canSave) return
    saving = true
    error = ''
    const body = { child_id: childId, subject_id: subjectId, work_type_id: workTypeId, value, school_coef: coefNum, grade_date: date }
    try {
      if (grade) {
        await put(`/api/grades/${grade.id}`, body)
        toast('Оценка исправлена')
      } else {
        const g = await post('/api/grades', body)
        localStorage.setItem('lastSubject', subjectId)
        const id = g?.id ?? g?.grades?.[0]?.id
        toast(`Сохранено: ${signed(g?.amount ?? total)} ${app.settings.currency || ''}`.trim(), id ? async () => { await del(`/api/grades/${id}`); bump() } : null)
        value = null
      }
      bump()
      onsaved()
    } catch (e) {
      error = e.message
    } finally {
      saving = false
    }
  }

  function key(e) {
    if (!desk) return
    const tag = e.target?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || e.ctrlKey || e.metaKey || e.altKey) return
    const v = gradeFromKey(e)
    if (v != null) { value = v; e.preventDefault() }
    else if (e.key === 'Enter') { save(); e.preventDefault() }
  }
  const focusOnMount = (n) => n.focus()
</script>

<svelte:window onkeydown={key} />

{#if desk}
  <div class="m-section">
    <div class="z-label">Предмет</div>
    <div class="z-subjects z-subjects--compact" bind:this={subjGrid}>
      {#each compact as s (s.id)}
        <button class="z-subject" aria-pressed={subjectId === s.id} title={s.name} onclick={() => (subjectId = s.id)}><SubjectMark id={s.id} /><span class="z-subject__name">{s.name}</span></button>
      {/each}
      {#if compact.length < subjects.length}
        <button class="z-subject z-subject--more" aria-pressed="false" aria-haspopup="listbox" aria-expanded={allOpen} bind:this={moreBtn} onclick={() => (allOpen = !allOpen)}><span class="z-subject__mark"><Icon name="search" size={18} /></span><span class="z-subject__name">Все предметы</span></button>
      {/if}
    </div>
    {#if allOpen}
      <Menu anchor={subjGrid} onclose={() => (allOpen = false)} onkeydown={subjKey}>
        <input class="z-input z-menu__search" id="qf-subj-search" placeholder="Найти предмет" aria-label="Найти предмет" bind:value={subjQuery} use:focusOnMount />
        <div role="listbox" aria-label="Предмет" style="display:contents">
          {#each found as s, i (s.id)}
            <button type="button" class="z-menu__item" role="option" aria-selected={s.id === subjectId} bind:this={subjItems[i]} onclick={() => pickSubject(s.id)}><SubjectMark id={s.id} /><span class="z-menu__label">{s.name}</span>{#if s.id === subjectId}<Icon name="check" size={18} style="color:var(--brand)" />{/if}</button>
          {:else}
            <span class="z-caption" style="padding:var(--space-2)">Ничего не найдено</span>
          {/each}
        </div>
      </Menu>
    {/if}
  </div>
{:else}
  <div class="m-section">
    <div class="z-label">Предмет</div>
    <div class="z-subjects">
      {#each visible as s (s.id)}
        <button class="z-subject" aria-pressed={subjectId === s.id} onclick={() => (subjectId = s.id)}><SubjectMark id={s.id} /><span class="z-subject__name">{s.name}</span></button>
      {/each}
      {#if visible.length < subjects.length}
        <button class="z-subject" aria-pressed="false" onclick={() => (showAll = true)}><span class="z-subject__mark">…</span><span class="z-subject__name">Все предметы</span></button>
      {/if}
    </div>
  </div>
{/if}

<div class="m-section">
  <div class="z-label">Оценка</div>
  <div class="z-grade-picker {desk ? 'qf-picker' : ''}" role="group" aria-label="Оценка">
    {#each MARKS as g}
      {@const a = amt(g)}
      <button class="z-grade-tile g{g}" aria-pressed={value === g} onclick={() => (value = value === g ? null : g)}>
        <span style="font:800 28px/32px var(--font-display);color:inherit">{g}</span>
        <span style="font:600 12px/16px var(--font-sans);font-variant-numeric:tabular-nums">{a == null ? '·' : signed(a)}</span>
      </button>
    {/each}
  </div>
  <div class="z-grade-picker z-grade-picker--pass {desk ? 'qf-pass' : ''}" role="group" aria-label="Без отметки">
    {#each [PASS, FAIL] as g}
      {@const a = amt(g)}
      <button class="z-grade-tile {g === PASS ? 'gp' : 'gf'}" aria-pressed={value === g} onclick={() => (value = value === g ? null : g)}>
        <b><Icon name={g === PASS ? 'check' : 'x'} size={null} />{gradeWord(g)}</b>
        <span>{a == null ? '·' : signed(a)}</span>
      </button>
    {/each}
  </div>
</div>

{#if desk}
  <div class="qf-row">
    <div class="m-section"><div class="z-label">Тип работы</div><Select label="Тип работы" options={wtOpts} value={workTypeId} onchange={(id) => (workTypeId = id)} /></div>
    <div class="m-section"><div class="z-label">Коэф. учителя</div><Select label="Коэффициент учителя" options={coefOpts} value={customCoef ? 'custom' : schoolCoef} display={customCoef ? '×' + (coefText || '?') : null} onchange={pickCoef} /></div>
  </div>
  {#if customCoef}<input class="z-input z-num" inputmode="decimal" bind:value={coefText} aria-label="Коэффициент учителя" placeholder="например, 0,5" />{/if}
  <div class="m-section">
    <div class="z-label">Дата</div>
    <div class="z-chips">
      <button class="z-chip" aria-pressed={!pickDate && date === t} onclick={() => setDate('today')}>Сегодня</button>
      <button class="z-chip" aria-pressed={!pickDate && date === yest} onclick={() => setDate('yest')}>Вчера</button>
      <span class="qf-date">
        <button class="z-chip" aria-pressed={pickDate} onclick={openDate}><Icon name="calendar" size={16} />{pickDate ? dayMonth(date) : 'Выбрать дату'}</button>
        <input type="date" max={t} bind:value={date} bind:this={dateInput} tabindex="-1" aria-hidden="true" />
      </span>
    </div>
  </div>
{:else}
  <div class="m-section">
    <div class="z-label">Тип работы</div>
    <div class="z-chips">
      {#each workTypes as w (w.id)}
        <button class="z-chip" aria-pressed={workTypeId === w.id} onclick={() => (workTypeId = w.id)}>{w.name}{#if w.coef !== 1}<small>{fmtCoef(w.coef)}</small>{/if}</button>
      {/each}
    </div>
  </div>

  {#if !more}
    <button class="z-btn z-btn--secondary" style="justify-content:space-between;min-height:48px" onclick={() => (more = true)}>
      <span style="white-space:nowrap">{dateLabel} · коэф. {fmtCoef(coefNum || 1)}</span><span style="color:var(--brand);font-size:15px">Изменить</span>
    </button>
  {:else}
    <div class="m-section">
      <div class="z-label">Дата</div>
      <div class="z-chips">
        <button class="z-chip" aria-pressed={!pickDate && date === t} onclick={() => setDate('today')}>Сегодня</button>
        <button class="z-chip" aria-pressed={!pickDate && date === yest} onclick={() => setDate('yest')}>Вчера</button>
        <button class="z-chip" aria-pressed={pickDate} onclick={() => setDate('other')}>{pickDate ? dayMonth(date) : 'Выбрать дату'}</button>
      </div>
      {#if pickDate}<input class="z-input" type="date" max={t} bind:value={date} aria-label="Дата оценки" />{/if}
    </div>
    <div class="m-section">
      <div class="z-label">Коэффициент учителя</div>
      <div class="z-chips">
        {#each [1, 1.5, 2] as c}
          <button class="z-chip" aria-pressed={!customCoef && schoolCoef === c} onclick={() => setCoef(c)}>{fmtCoef(c)}</button>
        {/each}
        <button class="z-chip" aria-pressed={customCoef} onclick={() => (customCoef = true)}>Другой…</button>
      </div>
      {#if customCoef}<input class="z-input z-num" inputmode="decimal" bind:value={coefText} aria-label="Коэффициент учителя" placeholder="например, 0,5" />{/if}
    </div>
  {/if}
{/if}

{#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}

<div class="total-line {desk ? 'qf-total' : ''}" style="padding-top:2px">
  <div style="display:flex;flex-direction:column;min-width:0"><span class="z-caption">Начислится</span><span class="z-caption" style="font-size:12px">{formula}</span></div>
  <b style="color:{total > 0 ? 'var(--plus)' : total < 0 ? 'var(--minus)' : 'var(--ink-muted)'}">{total == null ? '—' : money(total, true)}</b>
</div>
<button class="z-btn z-btn--primary z-btn--block" disabled={!canSave} onclick={save}>{grade ? 'Сохранить правку' : 'Сохранить'}</button>
