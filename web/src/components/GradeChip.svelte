<script>
  import Icon from './Icon.svelte'
  import { PASS, FAIL } from '../lib/grades.js'
  let { value = null, icon = null, size = 'md', text = null, style = '', cls = '' } = $props()
  const pf = $derived(value === PASS ? 'pass' : value === FAIL ? 'fail' : null)
  const tone = $derived(value != null ? Math.max(1, Math.min(5, Math.round(+String(value).replace(',', '.')))) : null)
</script>

{#if icon}
  <span class="z-grade row-icon {size === 'lg' ? 'z-grade--lg' : ''} {cls}" {style}><Icon name={icon} /></span>
{:else if pf}
  <span class="z-grade z-grade--{pf} {size === 'lg' ? 'z-grade--lg' : ''} {cls}" {style} role="img" aria-label={pf === 'pass' ? 'Зачёт' : 'Не зачёт'}><Icon name={pf === 'pass' ? 'check' : 'x'} size={null} /></span>
{:else}
  <span class="z-grade z-grade--{tone} {size === 'lg' ? 'z-grade--lg' : ''} {cls}" {style}>{text ?? value}</span>
{/if}
