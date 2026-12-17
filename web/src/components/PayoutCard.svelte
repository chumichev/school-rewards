<script>
  import Icon from './Icon.svelte'
  import Amount from './Amount.svelte'
  import PayoutForm from './PayoutForm.svelte'
  import { toast, bump, isParent, isArchive, userName } from '../lib/state.svelte.js'
  import { del, post } from '../lib/api.js'
  import { longDate, dayMonthLong } from '../lib/format.js'
  import { methodName } from '../lib/labels.js'

  let { payout, onclose, editing = $bindable(false) } = $props()
  const canEdit = $derived(isParent() && payout.editable && !isArchive())

  async function remove() {
    const p = payout
    await del(`/api/payouts/${p.id}`)
    bump()
    onclose()
    toast('Выплата удалена', async () => {
      await post('/api/payouts', { child_id: p.child_id, amount: p.amount, payout_date: p.payout_date, academic_year_id: p.academic_year_id, method: p.method, comment: p.comment })
      bump()
    })
  }
</script>

{#if editing}
  <PayoutForm {payout} childId={payout.child_id} onsaved={() => { editing = false; onclose() }} />
  <button class="z-btn z-btn--ghost" onclick={() => (editing = false)}>Отмена</button>
{:else}
  <div class="breakdown">
    <div><span>Сумма</span><Amount n={-payout.amount} neutral /></div>
    <div><span>Способ</span><span>{methodName(payout.method)}</span></div>
    <div><span>Дата</span><span>{longDate(payout.payout_date)}</span></div>
    <div><span>Внёс</span><span>{userName(payout.created_by)}</span></div>
    {#if payout.comment}<div><span>Комментарий</span><span>{payout.comment}</span></div>{/if}
  </div>
  {#if canEdit}
    <div class="z-notice z-notice--info"><Icon name="info" /><span>Исправить можно до {dayMonthLong(payout.editable_until)} — 14 дней с момента ввода.</span></div>
    <div class="btn-row"><button class="z-btn z-btn--secondary" onclick={() => (editing = true)}>Изменить</button><button class="z-btn z-btn--danger" onclick={remove}>Удалить</button></div>
  {:else if !payout.editable}
    <div class="z-notice z-notice--warn"><Icon name="lock" /><span>Запись закрыта для правок {dayMonthLong(payout.editable_until)} — прошло 14 дней с момента ввода.</span></div>
  {/if}
{/if}
