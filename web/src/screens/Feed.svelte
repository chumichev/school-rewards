<script>
  import { isPassFail, gradeWord } from '../lib/grades.js'
  // Лента: баланс за год, оценки и выплаты по дням. Десктоп — таблица + панель быстрого ввода.
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import DesktopShell from '../components/DesktopShell.svelte'
  import Panel from '../components/Panel.svelte'
  import GradeForm from '../components/GradeForm.svelte'
  import EntryCard from '../components/EntryCard.svelte'
  import PayoutCard from '../components/PayoutCard.svelte'
  import { app, ui, link, today, year, isParent, isArchive, money, subject } from '../lib/state.svelte.js'
  import { loadGrades, loadPayouts, loadBalance, average, weekStart } from '../lib/data.js'
  import { relDay, yearShort, coef, dec, dayMonth, group, signed, plural } from '../lib/format.js'
  import { methodName } from '../lib/labels.js'

  let grades = $state([])
  let payouts = $state([])
  let balance = $state(null)
  let loaded = $state(false)
  let filter = $state('all')
  let selected = $state(null) // { kind: 'grade'|'payout', id }
  let editing = $state(false)
  let limit = $state(60)

  $effect(() => {
    void app.version
    const c = app.childId, y = app.yearId
    if (!c || !y) { loaded = true; return }
    Promise.all([loadGrades(c, y), loadPayouts(c, y), loadBalance(c, y)]).then(([g, p, b]) => {
      grades = g; payouts = p; balance = b; loaded = true
    })
  })
  $effect(() => { void app.childId; void app.yearId; selected = null })
  $effect(() => { if (ui.focusQuick) { selected = null; editing = false } })

  const items = $derived.by(() => {
    const list = []
    if (filter !== 'payouts') for (const g of grades) list.push({ kind: 'grade', date: g.grade_date, key: 'g' + g.id, ord: g.id, g })
    if (filter !== 'grades') for (const p of payouts) list.push({ kind: 'payout', date: p.payout_date, key: 'p' + p.id, ord: p.id, p })
    list.sort((a, b) => (a.date === b.date ? b.ord - a.ord : a.date < b.date ? 1 : -1))
    return list
  })
  const shown = $derived(items.slice(0, limit))
  const days = $derived.by(() => {
    const out = []
    for (const it of shown) {
      if (!out.length || out[out.length - 1].date !== it.date) out.push({ date: it.date, items: [] })
      out[out.length - 1].items.push(it)
    }
    return out
  })

  const ws = $derived(weekStart(today()))
  const week = $derived(grades.filter((g) => g.grade_date >= ws))
  const weekSum = $derived(week.reduce((s, g) => s + g.amount, 0))
  const lastPayout = $derived(payouts[0])
  const y = $derived(year())

  function open(it) {
    editing = false
    if (app.desktop) selected = { kind: it.kind, id: it.kind === 'grade' ? it.g.id : it.p.id }
    else ui.sheet = it.kind === 'grade' ? { kind: 'grade', id: it.g.id, title: it.g.subject_name } : { kind: 'payout', payout: it.p }
  }
  const selPayout = $derived(selected?.kind === 'payout' ? payouts.find((p) => p.id === selected.id) : null)
  const title = (it) => (it.kind === 'grade' ? it.g.subject_name : 'Выплата')
  const sub = (it) => {
    if (it.kind === 'payout') return methodName(it.p.method) + (it.p.comment ? ' · «' + it.p.comment + '»' : '')
    const g = it.g
    return (isPassFail(g.value) ? gradeWord(g.value) + ' · ' + g.work_type_name.toLowerCase() : g.work_type_name) + (g.school_coef !== 1 ? ' · ' + coef(g.school_coef) : '')
  }
  const locked = (it) => !(it.kind === 'grade' ? it.g.editable : it.p.editable)
</script>

{#snippet seg(style = '')}
  <div class="z-seg" role="group" aria-label="Показать" {style}>
    <button aria-pressed={filter === 'all'} onclick={() => (filter = 'all')}>Все</button>
    <button aria-pressed={filter === 'grades'} onclick={() => (filter = 'grades')}>Оценки</button>
    <button aria-pressed={filter === 'payouts'} onclick={() => (filter = 'payouts')}>Выплаты</button>
  </div>
{/snippet}

{#snippet emptyState()}
  <div class="z-card empty">
    {#if !app.childId}Добавьте ребёнка в разделе «Семья и доступ».
    {:else if isParent() && !isArchive()}Здесь появятся оценки и выплаты. {app.desktop ? 'Начните с панели «Быстрый ввод» справа.' : 'Нажмите «+», чтобы добавить первую оценку.'}
    {:else}Записей за этот год пока нет.{/if}
  </div>
{/snippet}

{#if app.desktop}
  <DesktopShell>
    <div class="z-cols" style="grid-template-columns:{selected || (isParent() && !isArchive() && app.childId) ? 'minmax(0,1fr) 400px' : 'minmax(0,1fr)'}">
      <div class="d-stack">
        <div class="z-pagehead"><h1>Лента</h1>{@render seg('width:300px')}</div>
        <div class="d-stats">
          <a class="z-balance" href="/payouts" use:link style="gap:2px;text-decoration:none;color:var(--ink)"><span class="z-caption">Баланс за {yearShort(y?.name)}</span><span class="d-stat__value" style="color:{balance?.remaining < 0 ? 'var(--minus)' : 'var(--ink)'}">{balance ? money(balance.remaining) : '—'}</span><span class="z-caption">{balance?.remaining < 0 ? 'аванс' : 'к выплате'}</span></a>
          <div class="z-card d-stat"><span class="z-caption">Эта неделя</span><span class="d-stat__value" style="color:{weekSum > 0 ? 'var(--plus)' : weekSum < 0 ? 'var(--minus)' : 'var(--ink)'}">{signed(weekSum)}</span><span class="z-caption">{week.length} {plural(week.length, 'оценка', 'оценки', 'оценок')}{week.length ? ' · ср. ' + dec(average(week)) : ''}</span></div>
          <div class="z-card d-stat"><span class="z-caption">Заработано за год</span><span class="d-stat__value">{balance ? group(balance.accrued) : '—'}</span><span class="z-caption">с {y ? dayMonth(y.start_date) : '—'}</span></div>
          <div class="z-card d-stat"><span class="z-caption">Выплачено</span><span class="d-stat__value">{balance ? group(balance.paid) : '—'}</span><span class="z-caption">{lastPayout ? 'последняя — ' + dayMonth(lastPayout.payout_date) : 'выплат не было'}</span></div>
        </div>
        {#if loaded && !items.length}
          {@render emptyState()}
        {:else}
          <table class="z-table">
            <thead><tr><th></th><th>Предмет</th><th>Тип работы</th><th class="num">Сумма</th><th></th></tr></thead>
            <tbody>
              {#each days as d (d.date)}
                <tr><td colspan="5" class="day"><span class="z-label">{relDay(d.date, today())}</span></td></tr>
                {#each d.items as it (it.key)}
                  <tr class="is-click {selected && (it.kind === 'grade' ? it.g.id : it.p.id) === selected.id && it.kind === selected.kind ? 'is-selected' : ''}" onclick={() => open(it)}>
                    <td style="width:48px">{#if it.kind === 'grade'}<GradeChip value={it.g.value} />{:else}<GradeChip icon="wallet" />{/if}</td>
                    <td style="font-weight:500">{title(it)}</td>
                    <td class="z-caption" style="color:var(--ink-muted)">{sub(it)}</td>
                    <td class="num">{#if it.kind === 'grade'}<Amount n={it.g.amount} />{:else}<Amount n={-it.p.amount} neutral />{/if}</td>
                    <td style="width:32px"><Icon name={locked(it) ? 'lock' : 'chevron-right'} size={18} style="color:var(--ink-muted)" label={locked(it) ? 'Правки закрыты' : ''} /></td>
                  </tr>
                {/each}
              {/each}
            </tbody>
          </table>
          {#if items.length > limit}<button class="z-btn z-btn--secondary" onclick={() => (limit += 100)}>Показать ещё</button>{/if}
        {/if}
      </div>
      {#if selected?.kind === 'grade'}
        {#key selected.id}
          <Panel title={editing ? 'Правка оценки' : subject(grades.find((g) => g.id === selected.id)?.subject_id)?.name || 'Оценка'} onclose={() => (selected = null)}>
            <EntryCard id={selected.id} onclose={() => (selected = null)} bind:editing />
          </Panel>
        {/key}
      {:else if selPayout}
        {#key selPayout.id}
          <Panel title={editing ? 'Правка выплаты' : 'Выплата'} onclose={() => (selected = null)}>
            <PayoutCard payout={selPayout} onclose={() => (selected = null)} bind:editing />
          </Panel>
        {/key}
      {:else if isParent() && !isArchive() && app.childId}
        {#key ui.focusQuick}
          <Panel title="Быстрый ввод" gap={14}>
            <GradeForm childId={app.childId} />
          </Panel>
        {/key}
      {/if}
    </div>
  </DesktopShell>
{:else}
  <MobileShell context>
    <a href="/payouts" use:link class="z-balance" style="text-decoration:none;color:var(--ink)">
      <div style="display:flex;justify-content:space-between;align-items:center"><span class="z-caption">Баланс за {yearShort(y?.name)}</span><span class="z-caption" style="display:flex;align-items:center;gap:2px">Выплаты<Icon name="chevron-right" size={16} /></span></div>
      <div class="z-balance__value {balance?.remaining < 0 ? 'is-neg' : ''}">{balance ? money(balance.remaining) : '—'}</div>
      <div class="z-balance__split"><div><span class="z-caption">Заработано за год</span><b>{balance ? money(balance.accrued) : '—'}</b></div><div><span class="z-caption">Выплачено</span><b>{balance ? money(balance.paid) : '—'}</b></div></div>
    </a>
    {@render seg()}
    {#if loaded && !items.length}
      {@render emptyState()}
    {:else}
      <div style="margin-top:-16px">
        {#each days as d (d.date)}
          <div class="z-label z-daylabel" style="padding:16px 4px 8px">{relDay(d.date, today())}</div>
          <div class="z-list">
            {#each d.items as it (it.key)}
              <button class="z-row {locked(it) ? 'z-row--locked' : ''}" style="width:100%;border:0;cursor:pointer;text-align:left" onclick={() => open(it)}>
                {#if it.kind === 'grade'}<GradeChip value={it.g.value} />{:else}<GradeChip icon="wallet" />{/if}
                <div class="z-row__main"><span class="z-row__title">{title(it)}</span><span class="z-caption">{sub(it)}</span></div>
                <div class="z-row__end">
                  {#if it.kind === 'grade'}<Amount n={it.g.amount} />{:else}<Amount n={-it.p.amount} neutral />{/if}
                  {#if locked(it)}<span class="z-lock"><Icon name="lock" size={18} label="Правки закрыты" /></span>{:else}<Icon name="chevron-right" size={18} style="color:var(--ink-muted)" />{/if}
                </div>
              </button>
            {/each}
          </div>
        {/each}
      </div>
      {#if items.length > limit}<button class="z-btn z-btn--secondary" onclick={() => (limit += 100)}>Показать ещё</button>{/if}
    {/if}
  </MobileShell>
{/if}
