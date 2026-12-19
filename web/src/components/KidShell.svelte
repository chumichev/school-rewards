<script>
  import Icon from './Icon.svelte'
  import SubjectMark from './SubjectMark.svelte'
  import { link } from '../lib/state.svelte.js'
  let { title, back = null, subjectId = null, children } = $props()
</script>

<div class="m-shell">
  <header class="m-header" style="padding:12px 8px 8px {back ? 4 : 20}px;min-height:64px">
    {#if back}<a class="z-iconbtn" href={back} use:link aria-label="Назад" style="width:56px;height:56px"><Icon name="chevron-left" size={24} /></a>{/if}
    {#if subjectId != null}<SubjectMark id={subjectId} size="lg" />{/if}
    <h1 style="flex:1;margin:0;font:800 26px/32px var(--font-display)">{title}</h1>
    <a class="z-iconbtn" href="/weekly" use:link aria-label="Итоги недели" style="width:56px;height:56px"><Icon name="bell" size={24} /></a>
  </header>
  <main class="m-main m-main--kid z-kid">{@render children()}</main>
</div>
