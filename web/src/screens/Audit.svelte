<script>
  import { gradeWord } from '../lib/grades.js'
  // Журнал изменений: кто, когда и что поменял.
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Page from '../components/Page.svelte'
  import { app, subject, userName } from '../lib/state.svelte.js'
  import { get, qs } from '../lib/api.js'
  import { dayMonth, localISO, time, group } from '../lib/format.js'
  import { methodName } from '../lib/labels.js'

  let items = $state([])
  let onlyChild = $state(true)
  let more = $state(true)
  async function load(before = 0) {
    const r = await get('/api/audit' + qs({ child_id: onlyChild ? app.childId : '', before_id: before || '', limit: 50 }))
    items = before ? [...items, ...r] : r
    more = r.length === 50
  }
  $effect(() => { void onlyChild; void app.childId; load() })

  const ACT = { create: 'добавил', update: 'изменил', delete: 'удалил' }
  const ENT = { grade: 'оценку', payout: 'выплату', subject: 'предмет', work_type: 'тип работы', scale: 'шкалу', subject_weight: 'вес предмета', work_type_coef: 'коэффициент', year: 'учебный год', period: 'четверть', user: 'пользователя', invite: 'приглашение', settings: 'настройки', backup: 'резервную копию' }
  function what(e) {
    const v = e.after || e.before || {}
    if (e.entity === 'grade') {
      const s = v.subject || subject(v.subject_id)?.name || ''
      if (e.action === 'update' && e.before?.value !== e.after?.value) return `${s}: ${gradeWord(e.before.value, true)} → ${gradeWord(e.after.value, true)}`
      return `${s}${v.value ? ': ' + gradeWord(v.value, true) : ''}${v.grade_date ? ' за ' + dayMonth(v.grade_date) : ''}`
    }
    if (e.entity === 'payout') return `${methodName(v.method)} ${v.amount ? group(v.amount) : ''}${v.payout_date ? ' от ' + dayMonth(v.payout_date) : ''}`
    return v.name || ''
  }
  const icon = (e) => (e.entity === 'grade' ? null : e.entity === 'payout' ? 'wallet' : 'history')
</script>

<Page title="Журнал изменений">
  {#snippet actions()}
    <div class="z-seg" role="group" aria-label="Чьи записи" style={app.desktop ? 'width:320px' : ''}><button aria-pressed={onlyChild} onclick={() => (onlyChild = true)}>{app.children.find((c) => c.id === app.childId)?.name || 'Ребёнок'}</button><button aria-pressed={!onlyChild} onclick={() => (onlyChild = false)}>Все</button></div>
  {/snippet}
  {#if items.length}
    <div class="z-list">
      {#each items as e (e.id)}
        {@const v = e.after || e.before || {}}
        <div class="z-row">
          {#if e.entity === 'grade' && v.value}<GradeChip value={v.value} />{:else}<GradeChip icon={icon(e) || 'history'} />{/if}
          <div class="z-row__main"><span class="z-row__title">{e.actor_name || 'Система'} {ACT[e.action] || e.action} {ENT[e.entity] || e.entity}</span><span class="z-caption">{what(e)}</span></div>
          <div class="z-row__end"><span class="z-caption">{dayMonth(localISO(e.at))}, {time(e.at)}</span></div>
        </div>
      {/each}
    </div>
    {#if more}<button class="z-btn z-btn--secondary" onclick={() => load(items[items.length - 1].id)}>Показать ещё</button>{/if}
  {:else}
    <div class="z-card empty">Изменений пока нет.</div>
  {/if}
</Page>
