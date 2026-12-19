<script>
  // Редактор предмета или типа работы: название и коэффициент с датой начала действия.
  import Icon from './Icon.svelte'
  import SubjectPicker from './SubjectPicker.svelte'
  import { app, today, toast, reloadCatalog } from '../lib/state.svelte.js'
  import { post, patch, del } from '../lib/api.js'
  import { short, coef as fmtCoef, parseCoef, fullDate, dayMonthLong, addDays } from '../lib/format.js'

  let { kind, item = null, onclose } = $props() // kind: 'subject' | 'work-type'
  const isSub = kind === 'subject'
  const cur = item ? (isSub ? item.weight : item.coef) : 1
  const presets = isSub ? [0.5, 1, 1.2, 1.5, 2] : [1, 1.5, 2, 3, 4]
  let name = $state(item?.name ?? '')
  let color = $state(item?.color || 'slate')
  let icon = $state(item?.icon || 'letters')
  let value = $state(cur)
  let custom = $state(!presets.includes(cur))
  let customText = $state(short(cur))
  let from = $state(today())
  let isFinal = $state(item?.is_final ?? false)
  let error = $state('')
  let busy = $state(false)
  const v = $derived(custom ? parseCoef(customText) : value)
  const changed = $derived(item && v !== cur)
  const chipH = $derived(app.desktop ? 'min-height:36px' : '')
  const base = isSub ? '/api/subjects' : '/api/work-types'
  const verPath = isSub ? 'weights' : 'coefs'
  const versions = $derived(item ? [...item.versions].sort((a, b) => (a.effective_from < b.effective_from ? 1 : -1)) : [])

  async function save() {
    error = ''
    if (!name.trim()) { error = 'Введите название'; return }
    if (!Number.isFinite(v) || v <= 0) { error = 'Коэффициент должен быть больше нуля'; return }
    busy = true
    try {
      if (!item) {
        const body = isSub ? { name: name.trim(), weight: v, sort_order: app.catalog.subjects.length, color, icon } : { name: name.trim(), coef: v, is_final: isFinal, sort_order: app.catalog.work_types.length }
        await post(base, body)
        toast(isSub ? 'Предмет добавлен' : 'Тип работы добавлен')
      } else {
        const p = {}
        if (name.trim() !== item.name) p.name = name.trim()
        if (!isSub && isFinal !== item.is_final) p.is_final = isFinal
        if (isSub && color !== item.color) p.color = color
        if (isSub && icon !== item.icon) p.icon = icon
        if (Object.keys(p).length) await patch(`${base}/${item.id}`, p)
        if (changed) await post(`${base}/${item.id}/${verPath}`, { effective_from: from, value: v })
        toast('Сохранено')
      }
      await reloadCatalog()
      onclose()
    } catch (e) { error = e.message } finally { busy = false }
  }
  async function archive() {
    try {
      if (item.has_grades) await patch(`${base}/${item.id}`, { archived: !item.archived })
      else await del(`${base}/${item.id}`)
      toast(item.has_grades ? (item.archived ? 'Снова в списке' : 'Скрыто: старые оценки остались') : 'Удалено')
      await reloadCatalog()
      onclose()
    } catch (e) { error = e.message }
  }
  async function dropVersion(ver) {
    try { await del(`${base}/${item.id}/${verPath}/${ver.id}`); await reloadCatalog(); toast('Версия удалена') } catch (e) { error = e.message }
  }
  function range(i) {
    const vv = versions[i]
    const next = versions[i - 1]
    const a = vv.effective_from <= '2000-01-01' ? 'с начала учёта' : (next ? fullDate(vv.effective_from) : 'с ' + fullDate(vv.effective_from))
    return next ? (vv.effective_from <= '2000-01-01' ? 'до ' + fullDate(addDays(next.effective_from, -1)) : a + ' – ' + fullDate(addDays(next.effective_from, -1))) : a
  }
</script>

{#if isSub}<SubjectPicker id={item?.id ?? null} bind:name bind:color bind:icon auto={!item} />{:else}<div class="z-field"><label for="ce-name">Название</label><input class="z-input" id="ce-name" bind:value={name} maxlength="80" /></div>{/if}
<div class="m-section">
  <div class="z-label">{isSub ? 'Вес предмета' : 'Коэффициент'}</div>
  <div class="z-chips">
    {#each presets as p}<button class="z-chip" style={chipH} aria-pressed={!custom && value === p} onclick={() => { custom = false; value = p }}>{fmtCoef(p)}</button>{/each}
    <button class="z-chip" style={chipH} aria-pressed={custom} onclick={() => (custom = true)}>Другой</button>
  </div>
  {#if custom}<input class="z-input z-num" inputmode="decimal" bind:value={customText} aria-label="Свой коэффициент" />{/if}
</div>
{#if !isSub}
  <label class="z-row" style="padding:0;min-height:44px;background:transparent;cursor:pointer"><input type="checkbox" bind:checked={isFinal} style="width:20px;height:20px" /><span class="z-row__main"><span class="z-row__title">Итоговая оценка</span><span class="z-caption">Четвертные и годовые не входят в средний и прогноз</span></span></label>
{/if}
{#if changed}
  <div class="z-field"><label for="ce-from">Действует с</label><input class="z-input" id="ce-from" type="date" bind:value={from} /></div>
  <div class="z-notice z-notice--info"><Icon name="info" /><span>Было {fmtCoef(cur)}. Новое значение применится к оценкам с {dayMonthLong(from)}, прошлые не изменятся.</span></div>
{/if}
{#if versions.length > 1}
  <div style="display:flex;flex-direction:column;gap:6px">
    <div class="z-label">История</div>
    {#each versions as ver, i (ver.id)}
      <div class="z-caption" style="display:flex;align-items:center;gap:8px"><span style="flex:1">{range(i)} — {fmtCoef(ver.value)}</span>{#if i === 0 && ver.effective_from > '2000-01-01'}<button class="z-btn z-btn--ghost" style="min-height:28px;padding:0 6px;font-size:13px" onclick={() => dropVersion(ver)}>Отменить</button>{/if}</div>
    {/each}
  </div>
{/if}
{#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
<div class={app.desktop && item ? 'btn-row' : ''} style={app.desktop && item ? '' : 'display:flex;flex-direction:column;gap:8px'}>
  <button class="z-btn z-btn--primary {app.desktop ? '' : 'z-btn--block'}" disabled={busy} onclick={save}>{item ? 'Сохранить' : 'Добавить'}</button>
  {#if item}<button class="z-btn z-btn--ghost" onclick={archive}>{item.has_grades ? (item.archived ? 'Вернуть в список' : isSub ? 'Скрыть предмет' : 'Скрыть тип') : 'Удалить'}</button>{/if}
</div>
