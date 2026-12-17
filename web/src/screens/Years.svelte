<script>
  // Учебные годы и четверти. Оценка попадает в год и четверть по своей дате.
  import Icon from '../components/Icon.svelte'
  import Page from '../components/Page.svelte'
  import { app, today, toast, reloadCatalog, currentYearId, isParent } from '../lib/state.svelte.js'
  import { post, put, del } from '../lib/api.js'
  import { dotDate, dayMonth, yearShort, addDays } from '../lib/format.js'

  let edit = $state(null) // { kind: 'year'|'period'|'new-year'|'new-period', ... }
  let form = $state({})
  let error = $state('')
  const t = $derived(today())
  const years = $derived([...app.catalog.years].sort((a, b) => (a.start_date < b.start_date ? 1 : -1)))
  const cur = $derived(years.find((y) => y.id === currentYearId()))
  const upcoming = $derived(years.filter((y) => y.start_date > t))
  const past = $derived(years.filter((y) => y.end_date < t && y.id !== cur?.id))
  const next = $derived.by(() => {
    const last = years[0]
    const sy = last ? +last.start_date.slice(0, 4) + 1 : +t.slice(0, 4)
    return { name: `${sy}–${sy + 1}`, start_date: `${sy}-09-01`, end_date: `${sy + 1}-05-31` }
  })

  function open(kind, item, year) {
    error = ''
    edit = { kind, item, year }
    form = item ? { name: item.name, start_date: item.start_date, end_date: item.end_date } : kind === 'new-year' ? { ...next } : { name: `${(year?.periods.length || 0) + 1} четверть`, start_date: year?.periods.at(-1) ? addDays(year.periods.at(-1).end_date, 1) : year.start_date, end_date: year.end_date }
  }
  async function save() {
    error = ''
    try {
      if (edit.kind === 'new-year') await post('/api/years', form)
      else if (edit.kind === 'year') await put(`/api/years/${edit.item.id}`, form)
      else if (edit.kind === 'new-period') await post(`/api/years/${edit.year.id}/periods`, form)
      else await put(`/api/periods/${edit.item.id}`, form)
      await reloadCatalog()
      toast('Сохранено')
      edit = null
    } catch (e) { error = e.message }
  }
  async function remove() {
    try {
      await del(edit.kind === 'year' ? `/api/years/${edit.item.id}` : `/api/periods/${edit.item.id}`)
      await reloadCatalog()
      toast('Удалено')
      edit = null
    } catch (e) { error = e.message }
  }
  const title = $derived(!edit ? '' : edit.kind === 'new-year' ? 'Новый учебный год' : edit.kind === 'new-period' ? 'Новая четверть' : edit.item.name)
  const short = (y) => yearShort(y.name).replace(/^20/, '').replace('/', '/')
</script>

{#snippet yearBlock(y, label)}
  <div class="m-section">
    <div style="display:flex;justify-content:space-between;align-items:baseline;padding:0 4px"><span class="z-label">{label}</span><span class="z-caption">{dotDate(y.start_date)} – {dotDate(y.end_date)}</span></div>
    <div class="z-list">
      <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" disabled={!isParent()} onclick={() => open('year', y)}>
        <span class="z-grade" style="{y.id === cur?.id ? 'background:var(--brand);color:var(--on-brand)' : 'background:var(--surface-sunken);color:var(--ink)'};width:auto;padding:0 10px;font-size:16px">{yearShort(y.name).slice(2)}</span>
        <div class="z-row__main"><span class="z-row__title">{yearShort(y.name)} учебный год</span><span class="z-caption">{y.periods.length ? y.periods.length + ' четв.' : 'без четвертей'}{y.end_date < t ? ' · архив' : ''}</span></div>
        <div class="z-row__end"><Icon name="chevron-right" size={18} /></div>
      </button>
      {#each y.periods as p, i (p.id)}
        {@const now = p.start_date <= t && t <= p.end_date}
        <button class="z-row" style="min-height:52px;width:100%;border:0;cursor:pointer;text-align:left" disabled={!isParent()} onclick={() => open('period', p, y)}>
          <span class="z-grade" style="{now ? 'background:var(--brand-soft);color:var(--brand-strong)' : 'background:var(--surface-sunken);color:var(--ink)'};font-size:16px">{i + 1}</span>
          <div class="z-row__main"><span class="z-row__title">{p.name}{now ? ' · сейчас' : ''}</span><span class="z-caption">{dayMonth(p.start_date)} – {dayMonth(p.end_date)}</span></div>
        </button>
      {/each}
      {#if isParent() && y.end_date >= t}
        <button class="z-row" style="min-height:52px;width:100%;border:0;cursor:pointer;text-align:left;color:var(--brand)" onclick={() => open('new-period', null, y)}><span class="z-grade row-icon"><Icon name="plus" /></span><span class="z-row__title">Добавить четверть</span></button>
      {/if}
    </div>
  </div>
{/snippet}

{#snippet panel()}
  <div class="z-field"><label for="yr-n">Название</label><input class="z-input" id="yr-n" bind:value={form.name} /></div>
  <div class="form-grid2">
    <div class="z-field"><label for="yr-s">Начало</label><input class="z-input" id="yr-s" type="date" bind:value={form.start_date} /></div>
    <div class="z-field"><label for="yr-e">Конец</label><input class="z-input" id="yr-e" type="date" bind:value={form.end_date} /></div>
  </div>
  {#if edit.kind === 'new-year'}<div class="z-notice z-notice--info"><Icon name="info" /><span>Баланс нового года начнётся с нуля. Четверти можно добавить после создания.</span></div>{/if}
  {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
  <button class="z-btn z-btn--primary z-btn--block" onclick={save}>Сохранить</button>
  {#if edit.kind === 'year' || edit.kind === 'period'}<button class="z-btn z-btn--ghost" onclick={remove}>Удалить</button>{/if}
{/snippet}

<Page title="Учебные годы" panel={edit ? panel : null} panelTitle={title} onclosepanel={() => (edit = null)}>
  {#if cur}{@render yearBlock(cur, cur.start_date <= t && t <= cur.end_date ? 'Текущий' : 'Последний')}{/if}
  <div class="z-notice z-notice--info"><Icon name="info" /><span>Оценка попадает в год и четверть по своей дате. Даты четвертей поправьте по расписанию школы.</span></div>
  {#each upcoming as y (y.id)}{@render yearBlock(y, 'Следующий')}{/each}
  {#if past.length}
    <div class="m-section"><div class="z-label" style="padding:0 4px">Прошлые</div><div class="z-list">
      {#each past as y (y.id)}
        <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" disabled={!isParent()} onclick={() => open('year', y)}><span class="z-grade" style="background:var(--surface-sunken);color:var(--ink);width:auto;padding:0 10px;font-size:16px">{yearShort(y.name).slice(2)}</span><div class="z-row__main"><span class="z-row__title">{yearShort(y.name)} учебный год</span><span class="z-caption">{dotDate(y.start_date)} – {dotDate(y.end_date)} · архив</span></div><div class="z-row__end"><Icon name="chevron-right" size={18} /></div></button>
      {/each}
    </div></div>
  {/if}
  {#if isParent() && !upcoming.length}
    <button class="z-btn z-btn--secondary z-btn--block" style={app.desktop ? 'align-self:flex-start;width:auto' : ''} onclick={() => open('new-year')}><Icon name="plus" />Начать {yearShort(next.name)} учебный год</button>
  {/if}
</Page>
