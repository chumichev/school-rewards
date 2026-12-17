<script>
  // Правая панель (десктоп) — то же содержимое, что в листе на телефоне.
  import Icon from './Icon.svelte'
  let { title, onclose = null, aside = null, children, gap = null } = $props()
</script>

<div class="z-panel" style={gap ? `gap:${gap}px` : ''}>
  <div style="display:flex;align-items:center;justify-content:space-between;gap:12px">
    <h2 class="z-title">{title}</h2>
    {#if aside}{@render aside()}{/if}
    {#if onclose}<button class="z-iconbtn" aria-label="Закрыть" onclick={onclose}><Icon name="x" /></button>{/if}
  </div>
  {@render children()}
</div>
