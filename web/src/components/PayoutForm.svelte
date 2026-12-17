<script>
  // Запись или правка выплаты.
  import Icon from './Icon.svelte'
  import Kbd from './Kbd.svelte'
  import { app, today, toast, bump, money } from '../lib/state.svelte.js'
  import { post, put, del, get } from '../lib/api.js'
  import { addDays, group, dayMonth } from '../lib/format.js'
  import { METHODS } from '../lib/labels.js'

  let { payout = null, childId, onsaved = () => {} } = $props()
  const desk = $derived(app.desktop)
  const t = today()
  const yest = addDays(t, -1)

  let amountText = $state(payout ? group(payout.amount) : '')
  let method = $state(payout?.method ?? 'card')
  let date = $state(payout?.payout_date ?? t)
  let pickDate = $state(!!payout && payout.payout_date !== t && payout.payout_date !== yest)
  let comment = $state(payout?.comment ?? '')
  let remaining = $state(null)
  let saving = $state(false)
  let error = $state('')

  $effect(() => {
    void app.version
    if (!childId) return
    get(`/api/children/${childId}/balance`).then((b) => (remaining = b.remaining + (payout?.amount ?? 0))).catch(() => {})
  })

  const amount = $derived(parseInt(String(amountText).replace(/\D/g, ''), 10) || 0)
  const after = $derived(remaining == null ? null : remaining - amount)
  const chipH = $derived(desk ? 'min-height:36px' : '')

  function setAmount(n) { amountText = group(n) }
  function setDate(kind) {
    if (kind === 'today') { date = t; pickDate = false }
    else if (kind === 'yest') { date = yest; pickDate = false }
    else pickDate = true
  }

  async function save() {
    if (!amount || saving) return
    saving = true
    error = ''
    const body = { child_id: childId, amount, payout_date: date, method, comment }
    try {
      if (payout) {
        await put(`/api/payouts/${payout.id}`, body)
        toast('Выплата исправлена')
      } else {
        const p = await post('/api/payouts', body)
        toast('Выплата записана', async () => { await del(`/api/payouts/${p.id}`); bump() })
        amountText = ''
        comment = ''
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
    if (desk && e.key === 'Enter' && e.target?.tagName === 'INPUT') { save(); e.preventDefault() }
  }
</script>

<div class="z-field">
  <label for="po-sum">Сумма</label>
  <input class="z-input z-num" id="po-sum" inputmode="numeric" autocomplete="off" placeholder="0" bind:value={amountText} onkeydown={key} style="font:800 {desk ? '26px/34px' : '28px/36px'} var(--font-display);min-height:{desk ? 56 : 60}px" />
</div>
{#if remaining != null}
  <div class="z-chips">
    {#if remaining > 0}<button class="z-chip" style={chipH} aria-pressed={amount === remaining} onclick={() => setAmount(remaining)}>Весь баланс <small>{group(remaining)}</small></button>{/if}
    <button class="z-chip" style={chipH} aria-pressed={amount === 1000} onclick={() => setAmount(1000)}>1{'\u00a0'}000</button>
    <button class="z-chip" style={chipH} aria-pressed={amount === 2000} onclick={() => setAmount(2000)}>2{'\u00a0'}000</button>
  </div>
{/if}
{#if amount > 0 && after != null && after < 0}
  <div class="z-notice z-notice--info"><Icon name="info" /><span>Это аванс: баланс станет {money(after)} и закроется будущими оценками.</span></div>
{/if}
<div class="m-section">
  <div class="z-label">Как выплачено</div>
  <div class="z-chips">
    {#each METHODS as [k, name]}<button class="z-chip" style={chipH} aria-pressed={method === k} onclick={() => (method = k)}>{name}</button>{/each}
  </div>
</div>
<div class="m-section">
  <div class="z-label">Дата</div>
  <div class="z-chips">
    <button class="z-chip" style={chipH} aria-pressed={!pickDate && date === t} onclick={() => setDate('today')}>Сегодня</button>
    <button class="z-chip" style={chipH} aria-pressed={!pickDate && date === yest} onclick={() => setDate('yest')}>Вчера</button>
    <button class="z-chip" style={chipH} aria-pressed={pickDate} onclick={() => setDate('other')}>{pickDate ? dayMonth(date) : 'Выбрать дату'}</button>
  </div>
  {#if pickDate}<input class="z-input" type="date" max={t} bind:value={date} aria-label="Дата выплаты" />{/if}
</div>
<div class="z-field">
  <label for="po-cm">Комментарий <span class="z-caption">необязательно</span></label>
  <input class="z-input" id="po-cm" bind:value={comment} onkeydown={key} placeholder="Например: на велосипед" maxlength="500" />
</div>
{#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
<button class="z-btn z-btn--primary z-btn--block" disabled={!amount || saving} onclick={save}>
  {payout ? 'Сохранить правку' : 'Записать выплату'}{amount ? ' ' + money(amount) : ''}{#if desk}<Kbd>Enter</Kbd>{/if}
</button>
