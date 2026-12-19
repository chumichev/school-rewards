<script>
  import { isPassFail, gradeWord } from '../lib/grades.js'
  // Карточка записи: раскладка суммы, окно правки, журнал. Правка — тем же GradeForm.
  import Icon from './Icon.svelte'
  import GradeChip from './GradeChip.svelte'
  import Amount from './Amount.svelte'
  import GradeForm from './GradeForm.svelte'
  import { app, today, toast, bump, isParent, isArchive } from '../lib/state.svelte.js'
  import { get, del, post } from '../lib/api.js'
  import { short, relShort, weekday, dayMonth, dayMonthLong, longDate, time, localISO, diffDays } from '../lib/format.js'

  let { id, onclose, editing = $bindable(false) } = $props()
  let g = $state(null)
  let log = $state([])
  let error = $state('')

  $effect(() => {
    void app.version
    get(`/api/grades/${id}`).then((r) => (g = r)).catch((e) => (error = e.message))
    if (isParent()) get(`/api/audit?entity=grade&entity_id=${id}&limit=20`).then((r) => (log = r)).catch(() => {})
  })

  const b = $derived(g?.breakdown || {})
  const scaleFrom = $derived(app.catalog.scale_versions.find((v) => v.id === b.scale_version_id)?.effective_from)
  const canEdit = $derived(isParent() && g?.editable && !isArchive())

  function entered(g) {
    const d = localISO(g.created_at)
    const day = diffDays(today(), d) === 0 ? 'сегодня' : dayMonth(d)
    return `Оценка за ${weekday(g.grade_date)}, ${dayMonth(g.grade_date)} · внесена ${day} в ${time(g.created_at)}`
  }

  function describe(e) {
    const who = e.actor_name || 'Система'
    if (e.action === 'create') return `${who} добавил запись`
    if (e.action === 'delete') return `${who} удалил запись`
    const bf = e.before || {}, af = e.after || {}
    if (bf.value !== af.value) return `${who} изменил оценку ${gradeWord(bf.value, true)} → ${gradeWord(af.value, true)}`
    return `${who} изменил запись`
  }

  async function remove() {
    const snapshot = { child_id: g.child_id, subject_id: g.subject_id, work_type_id: g.work_type_id, value: g.value, school_coef: g.school_coef, grade_date: g.grade_date, comment: g.comment }
    try {
      await del(`/api/grades/${id}`)
      bump()
      onclose()
      toast('Запись удалена', async () => { await post('/api/grades', snapshot); bump() })
    } catch (e) { error = e.message }
  }
</script>

{#if error}
  <div class="z-notice z-notice--error"><span>{error}</span></div>
{:else if !g}
  <div class="skeleton"></div>
{:else if editing}
  <GradeForm grade={g} childId={g.child_id} onsaved={() => (editing = false)} />
  <button class="z-btn z-btn--ghost" onclick={() => (editing = false)}>Отмена</button>
{:else}
  <div style="display:flex;align-items:center;gap:12px">
    <GradeChip value={g.value} size="lg" />
    <div style="flex:1;display:flex;flex-direction:column;min-width:0"><span style="font:600 16px/22px var(--font-sans)">{isPassFail(g.value) ? gradeWord(g.value) + ' · ' + g.work_type_name.toLowerCase() : g.work_type_name}</span><span class="z-caption">{entered(g)}</span></div>
  </div>
  <div class="breakdown">
    <div><span>База за «{gradeWord(g.value, true)}»</span><span class="z-num">{b.base}</span></div>
    <div><span>Вес предмета</span><span class="z-num">×{short(b.subject_weight)}</span></div>
    <div><span>{g.work_type_name}</span><span class="z-num">×{short(b.work_type_coef)}</span></div>
    <div><span>Коэффициент учителя</span><span class="z-num">×{short(b.school_coef)}</span></div>
    {#if b.penalty_applied}<div><span>Штраф</span><span class="z-num">×{short(b.penalty_multiplier)}</span></div>{/if}
    <hr />
    <div style="align-items:center"><span style="font-weight:600">Итого</span><Amount n={g.amount} pill /></div>
    <div class="z-caption" style="padding:0 0 6px">{scaleFrom && scaleFrom > '2000-01-01' ? 'Шкала от ' + longDate(scaleFrom) : 'Шкала с начала учёта'}</div>
  </div>
  {#if g.comment}<p class="body" style="margin:0">{g.comment}</p>{/if}
  {#if canEdit}
    <div class="z-notice z-notice--info"><Icon name="info" /><span>Исправить можно до {dayMonthLong(g.editable_until)} — 14 дней с момента ввода.</span></div>
    <div class="btn-row"><button class="z-btn z-btn--secondary" onclick={() => (editing = true)}>Изменить</button><button class="z-btn z-btn--danger" onclick={remove}>Удалить</button></div>
  {:else if !g.editable}
    <div class="z-notice z-notice--warn"><Icon name="lock" /><span>Запись закрыта для правок {dayMonthLong(g.editable_until)} — прошло 14 дней с момента ввода.</span></div>
  {/if}
  {#if log.length}
    <div style="display:flex;flex-direction:column;gap:6px">
      <div class="z-label">Журнал изменений</div>
      {#each log as e (e.id)}<div class="z-caption">{dayMonth(localISO(e.at))}, {time(e.at)} · {describe(e)}</div>{/each}
    </div>
  {/if}
{/if}
