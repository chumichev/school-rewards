<script>
  // Выбор ребёнка и учебного года: лист на телефоне, поповер у бокового меню на десктопе.
  import Icon from './Icon.svelte'
  import Sheet from './Sheet.svelte'
  import { app, ui, setChild, setYear, currentYearId, avatarStyle, money, bump } from '../lib/state.svelte.js'
  import { get } from '../lib/api.js'
  import { yearShort } from '../lib/format.js'

  let pickChild = $state(app.childId)
  let pickYear = $state(app.yearId)
  let balances = $state({})
  const years = $derived([...(app.catalog?.years || [])].sort((a, b) => (a.start_date < b.start_date ? -1 : 1)))
  const cur = $derived(currentYearId())

  $effect(() => {
    for (const c of app.children) {
      get(`/api/children/${c.id}/balance`).then((b) => (balances[c.id] = b.remaining)).catch(() => {})
    }
  })

  function close() { ui.contextOpen = false }
  function apply() {
    if (pickChild) setChild(pickChild)
    if (pickYear) setYear(pickYear)
    bump()
    close()
  }
  function choose(c, y) {
    if (c != null) pickChild = c
    if (y != null) pickYear = y
    if (app.desktop) apply()
  }
  function key(e) {
    if (e.key === 'Escape') close()
  }
</script>

{#snippet body()}
  {#if app.children.length > 0}
    <div class="m-section">
      <div class="z-label">Ребёнок</div>
      <div class="z-list" style="box-shadow:inset 0 0 0 1px var(--line)">
        {#each app.children as c (c.id)}
          <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left;{app.desktop ? 'min-height:52px' : ''}" onclick={() => choose(c.id, null)}>
            <span class="z-context__avatar" style={avatarStyle(c.id)}>{c.name[0]}</span>
            <div class="z-row__main"><span class="z-row__title">{c.name}</span>{#if balances[c.id] != null}<span class="z-caption">Баланс {money(balances[c.id])}</span>{/if}</div>
            {#if pickChild === c.id}<Icon name="check" style="color:var(--brand)" />{/if}
          </button>
        {/each}
      </div>
    </div>
  {/if}
  <div class="m-section">
    <div class="z-label">Учебный год</div>
    <div class="z-chips">
      {#each years as y (y.id)}
        <button class="z-chip" style={app.desktop ? 'min-height:36px' : ''} aria-pressed={pickYear === y.id} onclick={() => choose(null, y.id)}>{yearShort(y.name)}{#if y.id === cur}<small>текущий</small>{/if}</button>
      {/each}
    </div>
    {#if !app.desktop}<p class="z-caption" style="margin:0">Лента, аналитика и итоги показываются за выбранный год. Баланс у каждого учебного года свой: 1 сентября он начинается с нуля.</p>{/if}
  </div>
{/snippet}

<svelte:window onkeydown={key} />

{#if app.desktop}
  <div class="popover-catch" role="presentation" onclick={close}></div>
  <div class="popover" role="dialog" aria-label="Ребёнок и учебный год" style="left:12px;top:120px">
    {@render body()}
    <span class="z-caption">Клавиши: <span class="z-kbd">Ctrl</span>+<span class="z-kbd">↑</span>/<span class="z-kbd">↓</span> — ребёнок, <span class="z-kbd">Ctrl</span>+<span class="z-kbd">←</span>/<span class="z-kbd">→</span> — год</span>
  </div>
{:else}
  <Sheet title="Чьи оценки показать" onclose={close}>
    {@render body()}
    <button class="z-btn z-btn--primary z-btn--block" onclick={apply}>Показать</button>
  </Sheet>
{/if}
