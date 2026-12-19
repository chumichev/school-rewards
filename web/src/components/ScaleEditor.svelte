<script>
  // Новая версия шкалы с даты: суммы за 5…1, зачёт, не зачёт и штраф.
  import Icon from './Icon.svelte'
  import { app, today, toast, reloadCatalog } from '../lib/state.svelte.js'
  import { post } from '../lib/api.js'
  import { parseCoef, short, dayMonthLong } from '../lib/format.js'
  let { onclose } = $props()
  const s = app.catalog.scale
  let from = $state(today())
  let a = $state({ 5: s.amount_5, 4: s.amount_4, 3: s.amount_3, 2: s.amount_2, 1: s.amount_1, pass: s.amount_pass, fail: s.amount_fail })
  let pen = $state(short(s.penalty_multiplier))
  let error = $state('')
  async function save() {
    error = ''
    try {
      await post('/api/scale-versions', { effective_from: from, amount_5: +a[5], amount_4: +a[4], amount_3: +a[3], amount_2: +a[2], amount_1: +a[1], amount_pass: +a.pass, amount_fail: +a.fail, penalty_multiplier: parseCoef(pen) })
      await reloadCatalog()
      toast('Новая шкала сохранена')
      onclose()
    } catch (e) { error = e.message }
  }
</script>

<div class="z-field"><label for="se-from">Действует с</label><input class="z-input" id="se-from" type="date" bind:value={from} /></div>
<div class="form-grid2">
  {#each [5, 4, 3, 2, 1] as g}
    <div class="z-field"><label for="se-{g}">За «{g}»</label><input class="z-input z-num" id="se-{g}" inputmode="numeric" bind:value={a[g]} /></div>
  {/each}
  <div class="z-field"><label for="se-pass">За «зачёт»</label><input class="z-input z-num" id="se-pass" inputmode="numeric" bind:value={a.pass} /></div>
  <div class="z-field"><label for="se-fail">За «не зачёт»</label><input class="z-input z-num" id="se-fail" inputmode="numeric" bind:value={a.fail} /></div>
  <div class="z-field"><label for="se-pen">Штраф за 3, 2, 1 и не зачёт</label><input class="z-input z-num" id="se-pen" inputmode="decimal" bind:value={pen} /></div>
</div>
<div class="z-notice z-notice--info"><Icon name="info" /><span>Шкала применится к оценкам с {dayMonthLong(from)}. Уже внесённые суммы не пересчитываются.</span></div>
{#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
<button class="z-btn z-btn--primary z-btn--block" onclick={save}>Сохранить шкалу</button>
