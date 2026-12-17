<script>
  // Кнопка «ребёнок · учебный год» в шапке (телефон) или в боковом меню (десктоп).
  import Icon from './Icon.svelte'
  import { app, ui, child, year, isArchive, avatarStyle } from '../lib/state.svelte.js'
  import { yearShort } from '../lib/format.js'
  let { box = false } = $props()
  const c = $derived(child())
  const y = $derived(year())
</script>

<button class="z-context {box ? 'z-context--box' : ''}" aria-haspopup="dialog" aria-expanded={ui.contextOpen} onclick={() => (ui.contextOpen = !ui.contextOpen)}>
  <span class="z-context__avatar" style={avatarStyle(c?.id)}>{c?.name?.[0] ?? '?'}</span>
  <span class="z-context__text" style={box ? 'flex:1' : ''}>
    <span class="z-context__name">{c?.name ?? 'Нет детей'}</span>
    <span class="z-context__year">{y ? yearShort(y.name) + (isArchive() ? ' · архив' : ' учебный год') : 'Нет учебного года'}</span>
  </span>
  <Icon name="chevron-down" size={18} />
</button>
