<script>
  // Нижний лист (телефон). Закрывается по крестику, фону и Esc.
  import Icon from './Icon.svelte'
  let { title, onclose, children, gap = null } = $props()
  // Пока шторка открыта, страница под ней не прокручивается (iOS/Android PWA).
  $effect(() => {
    const b = document.body
    const prev = b.style.overflow
    b.style.overflow = 'hidden'
    return () => { b.style.overflow = prev }
  })
  // Фон шторки не скроллится; внутри самой шторки прокрутка разрешена.
  function stopBg(e) { if (e.target === e.currentTarget) e.preventDefault() }
  function key(e) { if (e.key === 'Escape') onclose?.() }
</script>

<svelte:window onkeydown={key} />
<div class="sheet-scrim" role="presentation" ontouchmove={stopBg} onclick={(e) => e.target === e.currentTarget && onclose?.()}>
  <div class="z-sheet" role="dialog" aria-modal="true" aria-label={title} style={gap ? `gap:${gap}px` : ''}>
    <div class="z-sheet__grip"></div>
    <div class="z-sheet__head"><h2 class="z-title">{title}</h2><button class="z-iconbtn" aria-label="Закрыть" onclick={onclose}><Icon name="x" /></button></div>
    {@render children()}
  </div>
</div>
