<script>
  import Icon from './Icon.svelte'
  let { value = null, icon = null, size = 'md', text = null, style = '', cls = '' } = $props()
  const tone = $derived(value != null ? Math.max(1, Math.min(5, Math.round(+String(value).replace(',', '.')))) : null)
</script>

{#if icon}
  <span class="z-grade row-icon {size === 'lg' ? 'z-grade--lg' : ''} {cls}" {style}><Icon name={icon} /></span>
{:else}
  <span class="z-grade z-grade--{tone} {size === 'lg' ? 'z-grade--lg' : ''} {cls}" {style}>{text ?? value}</span>
{/if}
