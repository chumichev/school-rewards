<script>
  // «Сводка» в аналитике (только родитель): периоды, помесячная таблица, начислено и удержано.
  import BarChart from './BarChart.svelte'
  import Dist from './Dist.svelte'
  import { app, year, isArchive, money } from '../lib/state.svelte.js'
  import { get, qs } from '../lib/api.js'
  import { dec, signed, group, dayMonth, monthName, yearShort, addDays } from '../lib/format.js'

  let { mobile = false } = $props()
  let data = $state(null)
  let failed = $state(false)

  $effect(() => {
    void app.version
    const c = app.childId, y = app.yearId
    if (!c || !y) return
    failed = false
    get(`/api/children/${c}/analytics/ledger` + qs({ year: y, year_id: y })).then((r) => (data = r)).catch(() => (failed = true))
  })

  const y = $derived(year())
  const cur = $derived(app.settings?.currency || '')
  const nz = (v, f = signed) => (v ? f(v) : '–')

  // Все месяцы учебного года; будущие дорисованы пустыми.
  const rows = $derived.by(() => {
    if (!y || !data) return []
    const by = Object.fromEntries(data.months.map((m) => [m.month, m]))
    const out = []
    let d = y.start_date.slice(0, 7) + '-01'
    const last = y.end_date.slice(0, 7)
    for (let i = 0; i < 14; i++) {
      const key = d.slice(0, 7)
      if (key > last) break
      const m = by[key]
      out.push({ key, label: monthName(d).slice(0, 3).toLowerCase(), name: monthName(d), future: !m, current: !!m && !isArchive() && key === data.today.slice(0, 7), m })
      d = addDays(d.slice(0, 7) + '-28', 4).slice(0, 7) + '-01'
    }
    return out
  })
  const chart = $derived(rows.map((r) => ({ key: r.key, label: r.label, full: r.name, plus: r.m?.plus || 0, minus: r.m?.minus || 0, future: r.future, current: r.current })))
  const periods = $derived(data ? [
    { name: 'Сегодня', sub: dayMonth(data.periods.today.from), r: data.periods.today },
    { name: 'Эта неделя', sub: dayMonth(data.periods.week.from) + ' – ' + dayMonth(data.periods.week.to), r: data.periods.week },
    { name: 'Учебный год', sub: yearShort(y?.name), r: data.periods.year },
  ] : [])
  const distLine = (d) => [5, 4, 3, 2, 1].filter((k) => d[k]).map((k) => `${k} — ${d[k]}`).join(' · ')
  const mobileMonths = $derived([...rows].filter((r) => !r.future).reverse())
</script>

{#snippet head(first)}
  <thead><tr>
    <th>{first}</th><th class="num">Оценок</th><th class="num">Средний</th>
    {#each [5, 4, 3, 2, 1] as k}<th class="num"><span class="z-grade z-grade--{k}">{k}</span></th>{/each}
    <th class="num sep">Начислено</th><th class="num">Удержано</th><th class="num">Итого</th><th class="num sep">Выплачено</th><th class="num">Баланс</th>
  </tr></thead>
{/snippet}

{#snippet cells(r, empty = false)}
  {#if empty}
    <td class="num" colspan="12"></td>
  {:else}
    <td class="num">{r.count || '–'}</td><td class="num">{r.average != null ? dec(r.average) : '–'}</td>
    {#each ['5', '4', '3', '2', '1'] as k}<td class="num">{r.dist[k] || '–'}</td>{/each}
    <td class="num plus sep">{nz(r.plus)}</td><td class="num minus">{nz(r.minus)}</td>
    <td class="num" style="font-weight:600">{r.plus || r.minus ? signed(r.plus + r.minus) : '–'}</td>
    <td class="num sep">{r.paid ? group(r.paid) : '–'}</td>
    <td class="num" style="font-weight:700;color:{r.balance < 0 ? 'var(--minus)' : 'var(--ink)'}">{signed(r.balance)}</td>
  {/if}
{/snippet}

{#if failed}
  <div class="z-notice z-notice--error"><span>Не удалось загрузить сводку</span></div>
{:else if !data}
  <div class="skeleton" style="height:240px"></div>
{:else if !mobile}
  <div class="ledger-cols">
    <div class="ledger-tables">
      <div class="z-label">Периоды</div>
      <table class="z-table z-table--dense">
        {@render head('Период')}
        <tbody>
          {#each periods as p}<tr><td><b>{p.name}</b> <span class="z-caption">{p.sub}</span></td>{@render cells(p.r)}</tr>{/each}
        </tbody>
      </table>
      <div class="z-label">По месяцам</div>
      <table class="z-table z-table--dense">
        {@render head('Месяц')}
        <tbody>
          {#each rows as r (r.key)}
            <tr class={r.current ? 'is-current' : r.future ? 'is-future' : ''}>
              <td>{r.name}{#if r.current}&nbsp;<span class="z-caption">· идёт</span>{/if}</td>
              {#if r.future}<td class="num" colspan="12"></td>{:else}{@render cells(r.m)}{/if}
            </tr>
          {/each}
        </tbody>
        <tfoot><tr><td>Итого за год</td>{@render cells(data.periods.year)}</tr></tfoot>
      </table>
      <div class="z-caption">Суммы в {cur || 'баллах'}. Выплаты за лето входят в май.</div>
    </div>
    <div class="z-card ledger-chart">
      <span class="z-heading">Начислено и удержано</span>
      <div class="z-legend"><span><i style="background:var(--plus)"></i>Начислено</span><span><i style="background:var(--minus)"></i>Удержано</span></div>
      <BarChart months={chart} currency={cur} />
    </div>
  </div>
{:else}
  <div class="z-card" style="display:flex;flex-direction:column;gap:var(--space-3)">
    {#each periods as p, i}
      <div style="display:flex;justify-content:space-between;gap:12px;{i ? 'padding-top:12px;border-top:1px solid var(--line)' : ''}">
        <div style="min-width:0"><div class="z-heading">{p.name}</div><div class="z-caption">{p.sub} · {p.r.count} оц.{p.r.average != null ? ' · ср. ' + dec(p.r.average) : ''} · выпл. {p.r.paid ? group(p.r.paid) : 0}</div></div>
        <div style="text-align:right;white-space:nowrap;flex:none"><b class="z-num" style="font:700 17px/24px var(--font-sans)">{signed(p.r.plus + p.r.minus)}</b><div class="z-caption z-num"><span style="color:var(--plus)">{signed(p.r.plus)}</span> · <span style="color:var(--minus)">{signed(p.r.minus)}</span></div></div>
      </div>
    {/each}
  </div>
  <div class="z-card" style="display:flex;flex-direction:column;gap:var(--space-2)">
    <span class="z-heading">Начислено и удержано</span>
    <BarChart months={chart} h={140} w={340} currency={cur} />
    <div class="z-legend"><span><i style="background:var(--plus)"></i>Начислено</span><span><i style="background:var(--minus)"></i>Удержано</span></div>
  </div>
  <div class="z-label">По месяцам</div>
  {#each mobileMonths as r (r.key)}
    <div class="z-month {r.current ? 'is-current' : ''}">
      <div class="z-month__head"><b>{r.name}</b>{#if r.current}<span class="z-caption">идёт</span>{/if}<span class="z-caption">{r.m.count} оц.{r.m.average != null ? ' · ср. ' + dec(r.m.average) : ''}</span></div>
      <div class="z-month__grid">
        <span>Начислено</span><span style="color:var(--plus)">{nz(r.m.plus)}</span>
        <span>Удержано</span><span style="color:var(--minus)">{nz(r.m.minus)}</span>
        <span>Выплачено</span><span>{r.m.paid ? group(r.m.paid) : '–'}</span>
      </div>
      {#if r.m.count}<Dist d={r.m.dist} height={8} /><div class="z-caption">{distLine(r.m.dist)}</div>{/if}
      <div class="z-month__total"><span>Итого {signed(r.m.plus + r.m.minus)}</span><span style="color:{r.m.balance < 0 ? 'var(--minus)' : 'var(--ink)'}">Баланс {signed(r.m.balance)}</span></div>
    </div>
  {/each}
{/if}
