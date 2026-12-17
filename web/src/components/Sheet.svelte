<script>
  // Нижний лист (телефон). Закрывается по крестику, фону и Esc.
  import Icon from './Icon.svelte'
  let { title, onclose, children, gap = null } = $props()
  function key(e) { if (e.key === 'Escape') onclose?.() }
</script>

<svelte:window onkeydown={key} />
<div class="sheet-scrim" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose?.()}>
  <div class="z-sheet" role="dialog" aria-modal="true" aria-label={title} style={gap ? `gap:${gap}px` : ''}>
    <div class="z-sheet__grip"></div>
    <div class="z-sheet__head"><h2 class="z-title">{title}</h2><button class="z-iconbtn" aria-label="Закрыть" onclick={onclose}><Icon name="x" /></button></div>
    {@render children()}
  </div>
</div>
