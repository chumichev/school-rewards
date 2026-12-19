<script>
  import { PASS, FAIL, gradeWord, scaleKey } from '../lib/grades.js'
  // Справочники: предметы, типы работ, шкала. Десктоп — таблица и панель; телефон — список и лист.
  import Icon from '../components/Icon.svelte'
  import SubjectMark from '../components/SubjectMark.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import DesktopShell from '../components/DesktopShell.svelte'
  import Surface from '../components/Surface.svelte'
  import Panel from '../components/Panel.svelte'
  import CatalogEditor from '../components/CatalogEditor.svelte'
  import ScaleEditor from '../components/ScaleEditor.svelte'
  import { app, route, navigate, today, toast, reloadCatalog, isParent } from '../lib/state.svelte.js'
  import { del } from '../lib/api.js'
  import { loadGrades } from '../lib/data.js'
  import { coef as fmtCoef, short, fullDate, longDate, addDays, signed } from '../lib/format.js'

  const tab = $derived(route.query.get('tab') || 'subjects')
  let editing = $state(null) // { kind, item } | { kind: 'scale' }
  let showArchived = $state(false)
  $effect(() => { void tab; editing = null })
  // Сколько оценок по предмету у выбранного ребёнка за выбранный год — видно, что предмет используется.
  let counts = $state({})
  $effect(() => {
    void app.version
    const c = app.childId, y = app.yearId
    if (!c || !y) return
    loadGrades(c, y).then((gs) => { const m = {}; for (const g of gs) m[g.subject_id] = (m[g.subject_id] || 0) + 1; counts = m }).catch(() => (counts = {}))
  })

  const subjects = $derived([...app.catalog.subjects].filter((s) => showArchived || !s.archived).sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name, 'ru')))
  const workTypes = $derived([...app.catalog.work_types].filter((s) => showArchived || !s.archived).sort((a, b) => a.sort_order - b.sort_order))
  const hasArchived = $derived(app.catalog.subjects.some((s) => s.archived) || app.catalog.work_types.some((s) => s.archived))
  const since = (item) => {
    const v = [...item.versions].filter((x) => x.effective_from <= today()).sort((a, b) => (a.effective_from < b.effective_from ? 1 : -1))[0]
    return v && v.effective_from > '2000-01-01' ? fullDate(v.effective_from) : 'с начала учёта'
  }
  const scales = $derived([...app.catalog.scale_versions].sort((a, b) => (a.effective_from < b.effective_from ? 1 : -1)))
  const curScale = $derived(scales.find((s) => s.effective_from <= today()))
  const future = $derived(scales.filter((s) => s.effective_from > today()))
  const past = $derived(scales.filter((s) => s.effective_from < (curScale?.effective_from ?? '')))
  const scaleLine = (s) => [5, 4, 3, 2, 1].map((g) => `${g}: ${signed(s['amount_' + g])}`).join(' · ') + ` · зачёт: ${signed(s.amount_pass)} · не зачёт: ${signed(s.amount_fail)} · штраф ×${short(s.penalty_multiplier)}`
  const scaleRange = (s) => {
    const next = scales[scales.indexOf(s) - 1]
    const a = s.effective_from <= '2000-01-01' ? 'С начала учёта' : longDate(s.effective_from)
    return next ? `${a} — ${longDate(addDays(next.effective_from, -1))}` : a
  }
  async function dropScale(s) { try { await del(`/api/scale-versions/${s.id}`); await reloadCatalog(); toast('Запланированная шкала отменена') } catch (e) { toast(e.message) } }

  const TABS = [['subjects', 'Предметы'], ['work-types', 'Типы работ'], ['scale', 'Шкала']]
  const titles = { subjects: 'Предметы', 'work-types': 'Типы работ', scale: 'Шкала вознаграждений' }
  const editTitle = $derived(!editing ? '' : editing.kind === 'scale' ? 'Новая шкала' : editing.item ? editing.item.name : editing.kind === 'subject' ? 'Новый предмет' : 'Новый тип работы')
  const close = () => (editing = null)
</script>

{#snippet scaleBody()}
  <div class="m-section">
    <div style="display:flex;justify-content:space-between;align-items:baseline;padding:0 4px"><span class="z-label">Сейчас действует</span><span class="z-caption">{curScale && curScale.effective_from > '2000-01-01' ? 'с ' + longDate(curScale.effective_from) : 'с начала учёта'}</span></div>
    <div class="z-list">
      {#each [5, 4, 3, 2, 1] as g}<div class="z-row" style="min-height:52px"><GradeChip value={g} /><div class="z-row__main"><span class="z-row__title">Оценка {g}</span></div><Amount n={curScale['amount_' + g]} pill /></div>{/each}
      <div class="z-row" style="min-height:52px"><GradeChip icon="scale" /><div class="z-row__main"><span class="z-row__title">Штраф за 3, 2, 1 и не зачёт</span><span class="z-caption">умножает отрицательную сумму</span></div><span class="z-amount" style="color:var(--ink)">×{short(curScale.penalty_multiplier)}</span></div>
    </div>
  </div>
  <div class="m-section">
    <div style="display:flex;justify-content:space-between;align-items:baseline;padding:0 4px"><span class="z-label">Без отметки</span><span class="z-caption">не входят в средний балл</span></div>
    <div class="z-list">
      {#each [PASS, FAIL] as g}<div class="z-row" style="min-height:52px"><GradeChip value={g} /><div class="z-row__main"><span class="z-row__title">{gradeWord(g)}</span></div><Amount n={curScale[scaleKey(g)]} pill /></div>{/each}
    </div>
  </div>
  <div class="z-notice z-notice--info"><Icon name="info" /><span>Итог = база × вес предмета × тип работы × коэф. учителя × штраф. Новая шкала действует с выбранной даты — старые оценки не пересчитываются.</span></div>
  {#if isParent()}<button class="z-btn z-btn--secondary z-btn--block" style={app.desktop ? 'align-self:flex-start;width:auto' : ''} onclick={() => (editing = { kind: 'scale' })}><Icon name="calendar" />Запланировать новую шкалу</button>{/if}
  {#if future.length}
    <div class="m-section"><div class="z-label" style="padding:0 4px">Запланировано</div><div class="z-list">
      {#each future as s (s.id)}<div class="z-row"><GradeChip icon="calendar" /><div class="z-row__main"><span class="z-row__title">С {longDate(s.effective_from)}</span><span class="z-caption">{scaleLine(s)}</span></div><button class="z-btn z-btn--ghost" onclick={() => dropScale(s)}>Отменить</button></div>{/each}
    </div></div>
  {/if}
  {#if past.length}
    <div class="m-section"><div class="z-label" style="padding:0 4px">Прошлые версии</div><div class="z-list">
      {#each past as s (s.id)}<div class="z-row"><GradeChip icon="history" /><div class="z-row__main"><span class="z-row__title">{scaleRange(s)}</span><span class="z-caption">{scaleLine(s)}</span></div></div>{/each}
    </div></div>
  {/if}
{/snippet}

{#snippet editor()}
  {#if editing?.kind === 'scale'}<ScaleEditor onclose={close} />
  {:else if editing}{#key editing.item?.id ?? 'new'}<CatalogEditor kind={editing.kind} item={editing.item} onclose={close} />{/key}{/if}
{/snippet}

{#if app.desktop}
  <DesktopShell>
    <div class="z-cols" style="grid-template-columns:{editing ? 'minmax(0,1fr) 400px' : 'minmax(0,1fr)'}">
      <div class="d-stack">
        <div class="z-pagehead"><h1>Справочники</h1>
          {#if tab === 'subjects'}<button class="z-btn z-btn--secondary" onclick={() => (editing = { kind: 'subject', item: null })}><Icon name="plus" />Добавить предмет</button>
          {:else if tab === 'work-types'}<button class="z-btn z-btn--secondary" onclick={() => (editing = { kind: 'work-type', item: null })}><Icon name="plus" />Добавить тип работы</button>{/if}
        </div>
        <div style="display:flex;gap:16px;align-items:center">
          <div class="z-seg" role="group" aria-label="Справочник" style="width:420px">{#each TABS as [k, n]}<button aria-pressed={tab === k} onclick={() => navigate('/catalogs?tab=' + k, true)}>{n}</button>{/each}</div>
          {#if hasArchived && tab !== 'scale'}<label class="z-caption" style="display:flex;gap:6px;align-items:center"><input type="checkbox" bind:checked={showArchived} />Показать скрытые</label>{/if}
        </div>
        {#if tab === 'subjects'}
          <table class="z-table">
            <thead><tr><th></th><th>Предмет</th><th class="num">Вес</th><th>Вес действует с</th><th class="num">Оценок</th><th></th></tr></thead>
            <tbody>{#each subjects as s (s.id)}<tr class="is-click {editing?.item?.id === s.id && editing.kind === 'subject' ? 'is-selected' : ''}" onclick={() => (editing = { kind: 'subject', item: s })}><td style="width:48px"><SubjectMark id={s.id} size="md" /></td><td style="font-weight:500">{s.name}{#if s.archived}<span class="z-caption"> · скрыт</span>{/if}</td><td class="num">{fmtCoef(s.weight)}</td><td>{since(s)}</td><td class="num">{counts[s.id] || '—'}</td><td style="width:32px"><Icon name="chevron-right" size={18} style="color:var(--ink-muted)" /></td></tr>{/each}</tbody>
          </table>
        {:else if tab === 'work-types'}
          <table class="z-table">
            <thead><tr><th>Тип работы</th><th class="num">Коэффициент</th><th>Действует с</th><th>Учёт</th><th></th></tr></thead>
            <tbody>{#each workTypes as w (w.id)}<tr class="is-click {editing?.item?.id === w.id && editing.kind === 'work-type' ? 'is-selected' : ''}" onclick={() => (editing = { kind: 'work-type', item: w })}><td style="font-weight:500">{w.name}{#if w.is_default}<span class="z-caption"> · по умолчанию</span>{/if}{#if w.archived}<span class="z-caption"> · скрыт</span>{/if}</td><td class="num">{fmtCoef(w.coef)}</td><td>{since(w)}</td><td class="z-caption" style="color:var(--ink-muted)">{w.is_final ? 'Итоговая, вне среднего' : 'В среднем и прогнозе'}</td><td style="width:32px"><Icon name="chevron-right" size={18} style="color:var(--ink-muted)" /></td></tr>{/each}</tbody>
          </table>
        {:else}
          {@render scaleBody()}
        {/if}
      </div>
      {#if editing}<Panel title={editTitle} onclose={close}>{@render editor()}</Panel>{/if}
    </div>
  </DesktopShell>
{:else}
  <MobileShell title={titles[tab]} back="/more" tabs={false}>
    {#if tab === 'scale'}
      {@render scaleBody()}
    {:else}
      <div class="z-list">
        {#each tab === 'subjects' ? subjects : workTypes as s (s.id)}
          <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" onclick={() => (editing = { kind: tab === 'subjects' ? 'subject' : 'work-type', item: s })}>
            {#if tab === 'subjects'}<SubjectMark id={s.id} size="md" />{/if}
            <div class="z-row__main"><span class="z-row__title">{s.name}</span><span class="z-caption">{tab === 'subjects' ? 'вес ' + fmtCoef(s.weight) : fmtCoef(s.coef) + (s.is_final ? ' · итоговая' : '')}{s.archived ? ' · скрыт' : ''}</span></div>
            <div class="z-row__end"><Icon name="chevron-right" size={18} /></div>
          </button>
        {/each}
      </div>
      <button class="z-btn z-btn--secondary z-btn--block" onclick={() => (editing = { kind: tab === 'subjects' ? 'subject' : 'work-type', item: null })}><Icon name="plus" />{tab === 'subjects' ? 'Добавить предмет' : 'Добавить тип работы'}</button>
      {#if hasArchived}<button class="z-btn z-btn--ghost" onclick={() => (showArchived = !showArchived)}>{showArchived ? 'Спрятать скрытые' : 'Показать скрытые'}</button>{/if}
    {/if}
    {#if editing}<Surface title={editTitle} onclose={close}>{@render editor()}</Surface>{/if}
  </MobileShell>
{/if}
