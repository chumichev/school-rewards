<script>
  // Аналитика за неделю / месяц / четверть / год: средний, распределение, баланс, предметы.
  import Icon from '../components/Icon.svelte'
  import SubjectMark from '../components/SubjectMark.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import Dist from '../components/Dist.svelte'
  import BalanceChart from '../components/BalanceChart.svelte'
  import Ledger from '../components/Ledger.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import DesktopShell from '../components/DesktopShell.svelte'
  import { app, today, year, isArchive, isParent, subject, workType, money } from '../lib/state.svelte.js'
  import { get, qs } from '../lib/api.js'
  import { loadGrades, average, weekStart } from '../lib/data.js'
  import { dec, delta, addDays, signed, plural, yearShort } from '../lib/format.js'
  import { PASS, FAIL } from '../lib/grades.js'

  let kind = $state(sessionStorage.getItem('an-kind') || 'quarter')
  let grades = $state([])
  let summary = $state(null)
  let forecast = $state(null)
  let balancePts = $state([])
  let prevYearAvg = $state(null)
  let compare = $state(false)
  // «Обзор | Сводка»: сводка только у родителя и админа
  let tab = $state(sessionStorage.getItem('an-tab') === 'ledger' && isParent() ? 'ledger' : 'overview')
  $effect(() => { sessionStorage.setItem('an-tab', tab) })
  const ledger = $derived(tab === 'ledger' && isParent())

  const y = $derived(year())
  const anchor = $derived(y ? (today() < y.end_date ? today() : y.end_date) : today())
  const periods = $derived(y?.periods || [])
  const period = $derived(periods.find((p) => p.start_date <= anchor && anchor <= p.end_date) || [...periods].reverse().find((p) => p.start_date <= anchor) || null)
  const prevPeriod = $derived(period ? periods.filter((p) => p.end_date < period.start_date).sort((a, b) => (a.start_date < b.start_date ? 1 : -1))[0] : null)

  // В архиве по умолчанию смотрим год целиком; без четвертей «Четверть» недоступна.
  let lastYear = null
  $effect(() => { const yid = app.yearId; if (yid !== lastYear) { lastYear = yid; kind = isArchive() ? 'year' : sessionStorage.getItem('an-kind') || 'quarter' } })
  $effect(() => { if (kind === 'quarter' && y && !periods.length) kind = 'year' })

  const range = $derived.by(() => {
    if (!y) return null
    if (kind === 'week') { const f = weekStart(anchor); return { from: f, to: addDays(f, 6), prevFrom: addDays(f, -7), prevTo: addDays(f, -1), label: 'неделю', prevLabel: 'к прошлой неделе' } }
    if (kind === 'month') {
      const f = anchor.slice(0, 8) + '01'
      const pf = new Date(f + 'T00:00:00Z'); pf.setUTCMonth(pf.getUTCMonth() - 1)
      const pfs = pf.toISOString().slice(0, 10)
      return { from: f, to: addDays(new Date(Date.UTC(+f.slice(0, 4), +f.slice(5, 7), 1)).toISOString().slice(0, 10), -1), prevFrom: pfs, prevTo: addDays(f, -1), label: 'месяц', prevLabel: 'к прошлому месяцу' }
    }
    if (kind === 'quarter' && period) return { from: period.start_date, to: period.end_date, periodId: period.id, prevFrom: prevPeriod?.start_date, prevTo: prevPeriod?.end_date, label: 'четверть', prevLabel: prevPeriod ? 'к прошлой четверти' : '', name: period.name, prevName: prevPeriod?.name }
    return { from: y.start_date, to: y.end_date, label: 'год', prevLabel: 'к прошлому году', year: true }
  })

  $effect(() => {
    void app.version
    const c = app.childId, yid = app.yearId, r = range
    if (!c || !yid || !r) return
    if (!isArchive()) sessionStorage.setItem('an-kind', kind)
    get(`/api/children/${c}/analytics/summary` + qs({ year_id: yid, from: r.year ? '' : r.from, to: r.year ? '' : r.to })).then((s) => (summary = s.summary))
    get(`/api/children/${c}/analytics/forecast` + qs({ year_id: yid, period_id: period?.id })).then((f) => (forecast = f)).catch(() => (forecast = null))
    get(`/api/children/${c}/analytics/balance` + qs({ year_id: yid })).then((b) => (balancePts = b.points)).catch(() => (balancePts = []))
    loadGrades(c, yid).then((g) => (grades = g))
    if (r.year) get(`/api/children/${c}/analytics/compare` + qs({ kind: 'year', year_id: yid })).then((cmp) => (prevYearAvg = cmp.previous?.average ?? null)).catch(() => (prevYearAvg = null))
  })

  const inRange = (g, f, t) => g.grade_date >= f && g.grade_date <= t
  const cur = $derived(range ? grades.filter((g) => inRange(g, range.from, range.to)) : [])
  const prev = $derived(range?.prevFrom ? grades.filter((g) => inRange(g, range.prevFrom, range.prevTo)) : [])
  const avg = $derived(summary?.average ?? null)
  const prevAvg = $derived(range?.year ? prevYearAvg : average(prev))
  const earned = $derived(cur.reduce((s, g) => s + g.amount, 0))

  const twoWeeks = (sid) => {
    const t = anchor
    const a = average(grades.filter((g) => g.subject_id === sid && g.grade_date > addDays(t, -14) && g.grade_date <= t))
    const b = average(grades.filter((g) => g.subject_id === sid && g.grade_date > addDays(t, -28) && g.grade_date <= addDays(t, -14)))
    return a != null && b != null ? a - b : null
  }
  const low = $derived(app.settings.low_average)
  const subjects = $derived.by(() => {
    const list = (summary?.subjects || []).filter((s) => s.count > 0).map((s) => {
      const fc = forecast?.subjects?.find((f) => f.subject_id === s.subject_id)
      const sg = cur.filter((g) => g.subject_id === s.subject_id)
      const byType = {}
      for (const g of sg) if (!g.is_final) (byType[g.work_type_id] ||= []).push(g)
      const prevS = average(prev.filter((g) => g.subject_id === s.subject_id))
      return { ...s, name: subject(s.subject_id)?.name || '—', trend: twoWeeks(s.subject_id), forecast: fc?.predicted ?? null, fivesToNext: fc?.fives_to_next, nextGrade: fc?.next_grade, earned: sg.reduce((a, g) => a + g.amount, 0), byType, prev: prevS }
    })
    return list.sort((a, b) => (subject(a.subject_id)?.sort_order ?? 0) - (subject(b.subject_id)?.sort_order ?? 0) || a.name.localeCompare(b.name, 'ru'))
  })
  const below = $derived(subjects.filter((s) => s.average != null && s.average < low))
  const dropped = $derived(subjects.filter((s) => s.trend != null && s.trend < -app.settings.drop_threshold))
  const byType = $derived((summary?.by_work_type || []).filter((w) => w.count).map((w) => `${(workType(w.work_type_id)?.name || '').toLowerCase()} ${dec(w.average)}`).join(' · '))

  const pts = $derived.by(() => {
    if (!range || range.year) return balancePts
    const ws = weekStart(range.from)
    const inside = balancePts.filter((p) => p.week_start >= ws && p.week_start <= range.to)
    const before = balancePts.filter((p) => p.week_start < ws).slice(-1)
    const all = [...before, ...inside]
    return all.length >= 2 ? all : balancePts.slice(-8)
  })

  const trendCls = (x) => (x == null || Math.abs(x) < 0.05 ? 'z-trend--flat' : x > 0 ? 'z-trend--up' : 'z-trend--down')
  const trendIcon = (x) => (x == null || Math.abs(x) < 0.05 ? 'minus' : x > 0 ? 'trending-up' : 'trending-down')
  const typeLine = (s) => Object.entries(s.byType).filter(([, gs]) => average(gs) != null).map(([id, gs]) => `${(workType(+id)?.name || '').slice(0, 5).toLowerCase()}. ${dec(average(gs))}`).join(' · ')
  const distLine = (d) => [...[5, 4, 3, 2, 1].filter((k) => d[k]).map((k) => `${k} — ${d[k]}`), d.pass && `зачёт — ${d.pass}`, d.fail && `не зачёт — ${d.fail}`].filter(Boolean).join(' · ')
  // Зачёты и не зачёты: в средний балл не входят, показываются отдельной строкой.
  const pfTotal = (d) => (d?.pass || 0) + (d?.fail || 0)
  const onlyPF = (s) => s.average == null && pfTotal(s.distribution) > 0
  const passLine = (d) => `${d.pass} ${plural(d.pass, 'зачёт', 'зачёта', 'зачётов')} из ${pfTotal(d)}`
  const notice = $derived.by(() => {
    const parts = []
    if (below.length) parts.push(below.map((s) => `${s.name} — средний ${dec(s.average)}`).join(', ') + `, ниже порога ${dec(low)}.`)
    if (dropped.length) parts.push('Просели за 2 недели: ' + dropped.map((s) => `${s.name} (${delta(s.trend)})`).join(', ') + '.')
    return parts.join(' ')
  })
  const kinds = [['week', 'Неделя'], ['month', 'Месяц'], ['quarter', 'Четверть'], ['year', 'Год']]
</script>

{#snippet seg(style = '')}
  <div class="z-seg" role="group" aria-label="Период" {style}>
    {#each kinds as [k, name]}<button aria-pressed={kind === k} disabled={k === 'quarter' && !periods.length} onclick={() => (kind = k)}>{name}</button>{/each}
  </div>
{/snippet}

{#snippet tabs(style = '')}
  {#if isParent()}
    <div class="z-seg" role="group" aria-label="Раздел" {style}>
      <button aria-pressed={!ledger} onclick={() => (tab = 'overview')}>Обзор</button>
      <button aria-pressed={ledger} onclick={() => (tab = 'ledger')}>Сводка</button>
    </div>
  {/if}
{/snippet}

{#snippet trend(x, suffix = '')}
  {#if x == null}<span class="z-caption">—</span>{:else}<span class="z-trend {trendCls(x)}"><Icon name={trendIcon(x)} size={16} />{delta(x)}{suffix}</span>{/if}
{/snippet}

{#snippet allGrades(h = 10)}
  <Dist d={summary?.distribution} height={h} />
  <div class="dist-legend">{#each [5, 4, 3, 2, 1] as k}<div><GradeChip value={k} /><span class="z-caption z-num" style="color:var(--ink)">{summary?.distribution?.[k] ?? 0}</span></div>{/each}</div>
  {#if pfTotal(summary?.distribution)}
    {@const d = summary.distribution}
    <div class="pf-line"><GradeChip value={PASS} /><span>Зачёты: <b class="z-num">{d.pass} из {pfTotal(d)}</b></span>{#if d.fail}<GradeChip value={FAIL} /><span class="z-caption">{d.fail} {plural(d.fail, 'не зачёт', 'не зачёта', 'не зачётов')} · в средний балл не входят</span>{:else}<span class="z-caption">в средний балл не входят</span>{/if}</div>
  {/if}
{/snippet}

{#if app.desktop}
  <DesktopShell>
    <div class="z-pagehead"><h1>Аналитика</h1>{@render tabs('width:220px')}{#if !ledger}{@render seg('width:420px')}{/if}{#if !ledger && range?.prevLabel}<button class="z-btn z-btn--secondary" aria-pressed={compare} onclick={() => (compare = !compare)}>{compare ? 'Скрыть сравнение' : 'Сравнить ' + (range.prevName ? 'с ' + range.prevName.replace('четверть', 'четвертью') : range.prevLabel.replace('к ', 'с ').replace('прошлой неделе', 'прошлой неделей').replace('прошлому месяцу', 'прошлым месяцем').replace('прошлому году', 'прошлым годом'))}</button>{/if}</div>
    {#if ledger}
      <Ledger />
    {:else}
    <div class="d-stats">
      <div class="z-card d-stat"><span class="z-caption">Средний балл</span><span class="d-stat__value">{dec(avg)}</span><span class="z-caption">{#if avg != null && prevAvg != null}{@render trend(avg - prevAvg, ' ' + range.prevLabel)}{:else}за {range?.label}{/if}</span></div>
      <div class="z-card d-stat"><span class="z-caption">Оценок</span><span class="d-stat__value">{summary?.count ?? 0}</span><span class="z-caption">{summary?.distribution?.[5] ?? 0} {plural(summary?.distribution?.[5] ?? 0, 'пятёрка', 'пятёрки', 'пятёрок')}</span></div>
      <div class="z-card d-stat"><span class="z-caption">Заработано</span><span class="d-stat__value" style="color:{earned > 0 ? 'var(--plus)' : earned < 0 ? 'var(--minus)' : 'var(--ink)'}">{money(earned, true)}</span><span class="z-caption">за {range?.label}</span></div>
      <div class="z-card d-stat"><span class="z-caption">Ниже порога {dec(low)}</span><span class="d-stat__value" style="color:{below.length ? 'var(--minus)' : 'var(--plus)'}">{below.length ? below.length + ' ' + plural(below.length, 'предмет', 'предмета', 'предметов') : 'Нет'}</span><span class="z-caption" style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{below.map((s) => s.name).join(', ') || 'все предметы выше порога'}</span></div>
    </div>
    <div style="display:grid;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr);gap:16px">
      <div class="z-card" style="display:flex;flex-direction:column;gap:8px"><div style="display:flex;justify-content:space-between;align-items:baseline"><span class="z-heading">Баланс и выплаты</span><span class="z-caption">{range?.name || yearShort(y?.name)}</span></div><BalanceChart points={pts} /></div>
      <div class="z-card" style="display:flex;flex-direction:column;gap:12px"><span class="z-heading">Все оценки</span>{@render allGrades(14)}{#if byType}<div class="z-caption">По типам работ: {byType}</div>{/if}</div>
    </div>
    {#if subjects.length}
      <table class="z-table">
        <thead><tr><th>Предмет</th><th class="num">Оценок</th><th class="num">Средний</th>{#if compare}<th class="num">{range.prevName || 'Раньше'}</th>{/if}<th>2 недели</th><th>Распределение</th><th style="text-align:center">Прогноз</th><th class="num">Итог</th></tr></thead>
        <tbody>
          {#each subjects as s (s.subject_id)}
            <tr>
              <td style="font-weight:500"><span style="display:flex;align-items:center;gap:10px"><SubjectMark id={s.subject_id} size="md" />{s.name}</span></td>
              <td class="num">{s.count}</td>
              <td class="num"><span class="z-avg" style="font-size:20px{s.average == null ? ';color:var(--ink-muted)' : ''}">{dec(s.average)}</span></td>
              {#if compare}<td class="num">{dec(s.prev)}</td>{/if}
              <td>{#if onlyPF(s)}<span class="z-caption">{passLine(s.distribution)}</span>{:else}{@render trend(s.trend)}{/if}</td>
              <td style="width:22%"><Dist d={s.distribution} /></td>
              <td style="text-align:center">{#if s.forecast}<GradeChip value={s.forecast} />{:else}<span class="z-caption">—</span>{/if}</td>
              <td class="num"><Amount n={s.earned} /></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <div class="z-card empty">За {range?.label} оценок нет.</div>
    {/if}
    {/if}
  </DesktopShell>
{:else}
  <MobileShell context>
    {@render tabs()}
    {#if ledger}
      <Ledger mobile />
    {:else}
    {@render seg()}
    <div class="stat3">
      <div class="z-card mini-stat"><span class="z-caption">Средний</span><b>{dec(avg)}</b><span class="z-caption">{#if avg != null && prevAvg != null}{@render trend(avg - prevAvg)}{:else}&nbsp;{/if}</span></div>
      <div class="z-card mini-stat"><span class="z-caption">Оценок</span><b>{summary?.count ?? 0}</b><span class="z-caption">за {range?.label}</span></div>
      <div class="z-card mini-stat"><span class="z-caption">Заработано</span><b style="color:{earned > 0 ? 'var(--plus)' : earned < 0 ? 'var(--minus)' : 'var(--ink)'}">{signed(earned)}</b><span class="z-caption">{app.settings.currency}</span></div>
    </div>
    <div class="z-card" style="display:flex;flex-direction:column;gap:10px"><span class="z-heading">Все оценки</span>{@render allGrades()}</div>
    {#if notice}<div class="z-notice z-notice--warn"><Icon name="trending-down" /><span>{notice}</span></div>{/if}
    <div class="z-card" style="display:flex;flex-direction:column;gap:8px"><div style="display:flex;justify-content:space-between;align-items:baseline"><span class="z-heading">Баланс за {range?.label}</span><span class="z-caption">{money(earned, true)}</span></div><BalanceChart points={pts} w={326} h={110} /></div>
    {#if subjects.length}
      <div class="z-label" style="margin-bottom:-8px">По предметам</div>
      {#each subjects as s (s.subject_id)}
        <div class="z-card" style="display:flex;flex-direction:column;gap:10px">
          <div style="display:flex;align-items:center;gap:12px">
            <div style="flex:1;min-width:0"><div class="z-heading">{s.name}</div><div class="z-caption">{s.count} {plural(s.count, 'оценка', 'оценки', 'оценок')}{#if s.average < low && s.forecast} · прогноз {range?.label === 'четверть' ? 'четверти' : ''}: {s.forecast}{:else if typeLine(s)} · {typeLine(s)}{/if}</div></div>
            <div style="text-align:right"><div class="z-avg" style={s.average == null ? 'color:var(--ink-muted)' : ''}>{dec(s.average)}</div>{#if onlyPF(s)}<span class="z-caption">{passLine(s.distribution)}</span>{:else}{@render trend(s.trend)}{/if}</div>
          </div>
          <Dist d={s.distribution} />
          <div class="z-caption">{distLine(s.distribution)}</div>
        </div>
      {/each}
    {/if}
    {/if}
  </MobileShell>
{/if}
