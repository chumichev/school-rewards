<script>
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import DesktopShell from '../components/DesktopShell.svelte'
  import Panel from '../components/Panel.svelte'
  import PayoutForm from '../components/PayoutForm.svelte'
  import PayoutCard from '../components/PayoutCard.svelte'
  import { app, ui, today, isParent, isArchive, money, userName } from '../lib/state.svelte.js'
  import { loadPayouts, loadBalance } from '../lib/data.js'
  import { fullDate, monthName, relShort, weekday, dayMonth, diffDays, plural } from '../lib/format.js'
  import { methodName } from '../lib/labels.js'

  let payouts = $state([])
  let balance = $state(null)
  let loaded = $state(false)
  let selected = $state(null)
  let editing = $state(false)

  $effect(() => {
    void app.version
    const c = app.childId, y = app.yearId
    if (!c || !y) { loaded = true; return }
    Promise.all([loadPayouts(c, y), loadBalance(c, y)]).then(([p, b]) => { payouts = p; balance = b; loaded = true })
  })
  $effect(() => { void app.childId; void app.yearId; selected = null })

  const months = $derived.by(() => {
    const out = []
    for (const p of payouts) {
      const m = p.payout_date.slice(0, 7)
      if (!out.length || out[out.length - 1].m !== m) out.push({ m, name: monthName(p.payout_date), items: [] })
      out[out.length - 1].items.push(p)
    }
    return out
  })
  const sel = $derived(payouts.find((p) => p.id === selected))
  const canAdd = $derived(isParent() && !isArchive() && !!app.childId)
  function when(d) {
    const n = diffDays(today(), d)
    return n < 7 ? (n === 0 ? 'Сегодня' : n === 1 ? 'Вчера' : weekday(d) + ', ' + dayMonth(d)) : dayMonth(d)
  }
</script>

{#if app.desktop}
  <DesktopShell>
    <div class="z-cols" style="grid-template-columns:{sel || canAdd ? 'minmax(0,1fr) 400px' : 'minmax(0,1fr)'}">
      <div class="d-stack">
        <div class="z-pagehead"><h1>Выплаты</h1></div>
        <div style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px">
          <div class="z-balance" style="gap:2px"><span class="z-caption">Осталось выплатить</span><span class="d-stat__value" style="color:{balance?.remaining < 0 ? 'var(--minus)' : 'var(--ink)'}">{balance ? money(balance.remaining) : '—'}</span></div>
          <div class="z-card d-stat"><span class="z-caption">Заработано за год</span><span class="d-stat__value">{balance ? money(balance.accrued) : '—'}</span><span class="z-caption">награды {balance ? money(balance.rewards) : ''} · штрафы {balance ? money(balance.penalties) : ''}</span></div>
          <div class="z-card d-stat"><span class="z-caption">Выплачено</span><span class="d-stat__value">{balance ? money(balance.paid) : '—'}</span><span class="z-caption">{payouts.length} {plural(payouts.length, 'выплата', 'выплаты', 'выплат')}</span></div>
        </div>
        {#if loaded && !payouts.length}
          <div class="z-card empty">Выплат за этот год ещё не было.</div>
        {:else}
          <table class="z-table">
            <thead><tr><th>Дата</th><th>Способ</th><th>Внёс</th><th>Комментарий</th><th class="num">Сумма</th><th></th></tr></thead>
            <tbody>
              {#each payouts as p (p.id)}
                <tr class="is-click {selected === p.id ? 'is-selected' : ''}" onclick={() => { selected = p.id; editing = false }}>
                  <td>{fullDate(p.payout_date)}</td>
                  <td style="font-weight:500">{methodName(p.method)}</td>
                  <td>{userName(p.created_by)}</td>
                  <td class="z-caption" style="color:var(--ink-muted)">{p.comment || '—'}</td>
                  <td class="num"><Amount n={-p.amount} neutral /></td>
                  <td style="width:32px"><Icon name={p.editable ? 'chevron-right' : 'lock'} size={18} style="color:var(--ink-muted)" /></td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </div>
      {#if sel}
        {#key sel.id}<Panel title={editing ? 'Правка выплаты' : 'Выплата ' + fullDate(sel.payout_date)} onclose={() => (selected = null)}><PayoutCard payout={sel} onclose={() => (selected = null)} bind:editing /></Panel>{/key}
      {:else if canAdd}
        <Panel title="Записать выплату"><PayoutForm childId={app.childId} /></Panel>
      {/if}
    </div>
  </DesktopShell>
{:else}
  <MobileShell context>
    <div class="z-balance">
      <span class="z-caption">Осталось выплатить</span>
      <div class="z-balance__value {balance?.remaining < 0 ? 'is-neg' : ''}">{balance ? money(balance.remaining) : '—'}</div>
      <div class="z-balance__split"><div><span class="z-caption">Заработано за год</span><b>{balance ? money(balance.accrued) : '—'}</b></div><div><span class="z-caption">Выплачено</span><b>{balance ? money(balance.paid) : '—'}</b></div></div>
    </div>
    {#if canAdd}<button class="z-btn z-btn--primary z-btn--block" onclick={() => (ui.sheet = { kind: 'payout-new' })}><Icon name="plus" />Записать выплату</button>{/if}
    {#if loaded && !payouts.length}
      <div class="z-card empty">Выплат за этот год ещё не было.</div>
    {/if}
    {#each months as m (m.m)}
      <div>
        <div class="z-label z-daylabel" style="padding:8px 4px">{m.name}</div>
        <div class="z-list">
          {#each m.items as p (p.id)}
            <button class="z-row {p.editable ? '' : 'z-row--locked'}" style="width:100%;border:0;cursor:pointer;text-align:left" onclick={() => (ui.sheet = { kind: 'payout', payout: p })}>
              <GradeChip icon="wallet" />
              <div class="z-row__main"><span class="z-row__title">{methodName(p.method)}</span><span class="z-caption">{when(p.payout_date)} · {userName(p.created_by)}{p.comment ? ' · «' + p.comment + '»' : ''}</span></div>
              <div class="z-row__end"><Amount n={-p.amount} neutral />{#if p.editable}<Icon name="chevron-right" size={18} />{:else}<span class="z-lock"><Icon name="lock" size={18} label="Правки закрыты" /></span>{/if}</div>
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </MobileShell>
{/if}
