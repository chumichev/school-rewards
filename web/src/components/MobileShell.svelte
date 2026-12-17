<script>
  // Телефон: шапка (переключатель ребёнка/года или заголовок с «Назад»), контент, панель вкладок.
  import Icon from './Icon.svelte'
  import ContextSwitch from './ContextSwitch.svelte'
  import { app, ui, route, link, navigate, isParent, isArchive, year } from '../lib/state.svelte.js'
  import { yearShort } from '../lib/format.js'
  let { title = null, back = null, context = false, tabs = true, actions = null, children, gap = false } = $props()
  const tab = $derived(route.path === '/' ? 'feed' : route.path.split('/')[1])
</script>

<div class="m-shell">
  {#if context}
    <header class="m-header"><ContextSwitch /><span style="flex:1"></span>{#if actions}{@render actions()}{/if}</header>
  {:else}
    <header class="m-header m-header--title {back ? '' : 'no-back'}">
      {#if back}<a class="z-iconbtn" href={back} use:link aria-label="Назад"><Icon name="chevron-left" /></a>{/if}
      <h1 class="z-title">{title}</h1>
      {#if actions}{@render actions()}{/if}
    </header>
  {/if}
  {#if context && isArchive()}
    <div class="z-archive" style="margin:0 16px 12px;border-radius:var(--radius-md)"><Icon name="history" /><span style="flex:1">Архив {yearShort(year()?.name)} — только просмотр</span></div>
  {/if}
  <main class="m-main {gap ? 'm-main--gap' : ''}" style={tabs ? '' : 'padding-bottom:24px'}>
    {@render children()}
  </main>
  {#if tabs}
    <nav class="z-tabbar m-tabbar" aria-label="Разделы">
      <a class="z-tab" href="/" use:link aria-current={tab === 'feed' ? 'page' : undefined}><Icon name="list" size={24} />Лента</a>
      <a class="z-tab" href="/analytics" use:link aria-current={tab === 'analytics' ? 'page' : undefined}><Icon name="bar-chart" size={24} />Аналитика</a>
      {#if isParent() && !isArchive()}
        <button class="z-fab" style="border:0;cursor:pointer" aria-label="Добавить оценку" onclick={() => (ui.sheet = { kind: 'grade-new' })}><Icon name="plus" size={24} /></button>
      {:else}<span></span>{/if}
      <a class="z-tab" href="/payouts" use:link aria-current={tab === 'payouts' ? 'page' : undefined}><Icon name="wallet" size={24} />Выплаты</a>
      <a class="z-tab" href="/more" use:link aria-current={!['feed', 'analytics', 'payouts'].includes(tab) ? 'page' : undefined}><Icon name="more" size={24} />Ещё</a>
    </nav>
  {/if}
</div>
