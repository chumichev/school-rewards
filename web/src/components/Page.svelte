<script>
  // Простая страница настроек: на десктопе — заголовок, содержимое и панель справа;
  // на телефоне — шапка с «Назад», содержимое и лист.
  import DesktopShell from './DesktopShell.svelte'
  import MobileShell from './MobileShell.svelte'
  import Panel from './Panel.svelte'
  import Sheet from './Sheet.svelte'
  import { app } from '../lib/state.svelte.js'
  let { title, back = '/more', actions = null, children, panel = null, panelTitle = '', onclosepanel = () => {}, tabs = false } = $props()
</script>

{#if app.desktop}
  <DesktopShell>
    <div class="z-cols" style="grid-template-columns:{panel ? 'minmax(0,1fr) 400px' : 'minmax(0,1fr)'}">
      <div class="d-stack">
        <div class="z-pagehead"><h1>{title}</h1>{#if actions}{@render actions()}{/if}</div>
        {@render children()}
      </div>
      {#if panel}<Panel title={panelTitle} onclose={onclosepanel}>{@render panel()}</Panel>{/if}
    </div>
  </DesktopShell>
{:else}
  <MobileShell {title} {back} tabs={tabs} gap>
    {@render children()}
    {#if actions}<div style="display:flex;flex-direction:column;gap:8px">{@render actions()}</div>{/if}
  </MobileShell>
  {#if panel}<Sheet title={panelTitle} onclose={onclosepanel}>{@render panel()}</Sheet>{/if}
{/if}
