<script>
  // Выбор цвета и иконки предмета (DS SubjectPicker): превью, название, кружки цвета, сетка иконок.
  // Пока родитель вводит название нового предмета, цвет и иконка подбираются сами (autoLook),
  // пока он не выберет что-то вручную.
  import Icon from './Icon.svelte'
  import SubjectMark from './SubjectMark.svelte'
  import { app, subjectLetters } from '../lib/state.svelte.js'
  import { SUBJ_COLORS, SUBJ_ICONS, autoLook } from '../lib/subjects.js'

  let { id = null, name = $bindable(''), color = $bindable('slate'), icon = $bindable('letters'), auto = false } = $props()
  let touched = $state(!auto)
  $effect(() => {
    if (touched) return
    const l = autoLook(name)
    color = l.color
    icon = l.icon
  })
  const pickColor = (id) => { touched = true; color = id }
  const pickIcon = (id) => { touched = true; icon = id }

  // Стрелки двигают выбор внутри сетки; фокус идёт за выбранной кнопкой.
  function arrows(e, list, cur, pick) {
    const grid = e.currentTarget
    const cols = getComputedStyle(grid).gridTemplateColumns.split(' ').length || 1
    const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -cols, ArrowDown: cols }[e.key]
    if (!step) return
    e.preventDefault()
    const i = list.findIndex((x) => x.id === cur)
    const j = Math.max(0, Math.min(list.length - 1, i + step))
    pick(list[j].id)
    grid.children[j]?.focus()
  }
</script>

<div class="z-subjpick z-subj--{color}" style="gap:14px">
  <div class="z-subjpick__preview"><SubjectMark size="xl" {id} {color} {icon} name={name || '?'} /><div style="display:flex;flex-direction:column;gap:2px;min-width:0"><b style="font:800 18px/24px var(--font-display);overflow-wrap:anywhere">{name.trim() || 'Новый предмет'}</b><span class="z-caption">так предмет выглядит везде</span></div></div>
  <div class="z-field"><label for="ce-name">Название</label><input class="z-input" id="ce-name" bind:value={name} maxlength="60" /></div>
  <div style="display:flex;flex-direction:column;gap:6px">
    <div class="z-label">Цвет</div>
    <div class="z-swatches" role="radiogroup" aria-label="Цвет" tabindex="-1" onkeydown={(e) => arrows(e, SUBJ_COLORS, color, pickColor)}>
      {#each SUBJ_COLORS as c (c.id)}<button type="button" class="z-swatch z-subj--{c.id}" role="radio" aria-checked={color === c.id} aria-pressed={color === c.id} aria-label={c.label} title={app.desktop ? c.label : undefined} tabindex={color === c.id ? 0 : -1} onclick={() => pickColor(c.id)}><Icon name="check" size={null} /></button>{/each}
    </div>
  </div>
  <div style="display:flex;flex-direction:column;gap:6px">
    <div class="z-label">Иконка</div>
    <div class="z-iconpick" role="radiogroup" aria-label="Иконка" tabindex="-1" onkeydown={(e) => arrows(e, SUBJ_ICONS, icon, pickIcon)}>
      {#each SUBJ_ICONS as ic (ic.id)}<button type="button" role="radio" aria-checked={icon === ic.id} aria-pressed={icon === ic.id} aria-label={ic.label} title={app.desktop ? ic.label : undefined} tabindex={icon === ic.id ? 0 : -1} onclick={() => pickIcon(ic.id)}>{#if ic.path}<svg class="z-icon" viewBox="0 0 24 24" aria-hidden="true">{@html ic.path}</svg>{:else}{subjectLetters(name || '?', id)}{/if}</button>{/each}
    </div>
  </div>
</div>
