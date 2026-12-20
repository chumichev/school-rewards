<script>
  // Всплывающее меню (DS .z-menu) под кнопкой-якорем. Позиционируется по окну (fixed),
  // поэтому не обрезается прокруткой панели. Закрывается по Esc, клику снаружи, прокрутке и ресайзу.
  import { onMount } from 'svelte'
  let { anchor, onclose, children, onkeydown = null, minWidth = 0 } = $props()
  let el = $state(null)
  let pos = $state('left:0;top:0;visibility:hidden')

  function place() {
    if (!anchor || !el) return
    const r = anchor.getBoundingClientRect()
    const w = Math.max(r.width, minWidth)
    const left = Math.max(8, Math.min(r.left, window.innerWidth - w - 8))
    const h = Math.min(el.scrollHeight, 360)
    const below = window.innerHeight - r.bottom - 12
    const up = below < Math.min(h, 200) && r.top - 12 > below
    const maxH = Math.max(120, Math.min(360, up ? r.top - 12 : below))
    pos = `left:${left}px;width:${w}px;max-height:${maxH}px;` + (up ? `bottom:${window.innerHeight - r.top + 4}px` : `top:${r.bottom + 4}px`)
  }

  onMount(() => {
    place()
    const outside = (e) => { if (!el?.contains(e.target) && !anchor?.contains(e.target)) onclose?.() }
    const scroll = (e) => { if (!el?.contains(e.target)) onclose?.() }
    document.addEventListener('pointerdown', outside, true)
    window.addEventListener('scroll', scroll, true)
    window.addEventListener('resize', onclose)
    return () => {
      document.removeEventListener('pointerdown', outside, true)
      window.removeEventListener('scroll', scroll, true)
      window.removeEventListener('resize', onclose)
    }
  })

  function key(e) {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); onclose?.(); anchor?.focus?.(); return }
    onkeydown?.(e)
  }
</script>

<div class="z-menu is-fixed" bind:this={el} style={pos} role="presentation" onkeydown={key}>{@render children()}</div>
