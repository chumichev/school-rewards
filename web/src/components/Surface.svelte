<script>
  // Лист на телефоне, панель на десктопе.
  import { app } from '../lib/state.svelte.js'
  import Sheet from './Sheet.svelte'
  import Panel from './Panel.svelte'
  let { title, onclose = null, aside = null, children, gap = null } = $props()
</script>

{#if app.desktop}
  <Panel {title} {onclose} {aside} {gap}>{@render children()}</Panel>
{:else}
  <Sheet {title} onclose={onclose || (() => {})} {gap}>{@render children()}</Sheet>
{/if}
