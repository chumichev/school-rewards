<script>
  import Logo from './Logo.svelte'
  // Десктоп (≥1024px): боковое меню 248px, справа — рабочая область на всю ширину.
  import Icon from './Icon.svelte'
  import ShortcutsHelp from './ShortcutsHelp.svelte'
  import ContextSwitch from './ContextSwitch.svelte'
  import { app, ui, route, link, navigate, isParent, isAdmin, isArchive, year, setChild, setYear, bump } from '../lib/state.svelte.js'
  import { yearShort, longDate } from '../lib/format.js'
  import { ROLES } from '../lib/labels.js'
  let { children } = $props()
  const cur = (p) => (route.path === p || (p !== '/' && route.path.startsWith(p + '/')) ? 'page' : undefined)
  const y = $derived(year())
  let help = $state(false)

  function key(e) {
    const tag = e.target?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
    if (ui.sheet && e.key === 'Escape') { ui.sheet = null; return }
    if (e.ctrlKey && !e.shiftKey && !e.altKey) {
      const kids = app.children, ys = [...app.catalog.years].sort((a, b) => (a.start_date < b.start_date ? -1 : 1))
      const ci = kids.findIndex((c) => c.id === app.childId), yi = ys.findIndex((x) => x.id === app.yearId)
      if (e.key === 'ArrowUp' && ci > 0) setChild(kids[ci - 1].id)
      else if (e.key === 'ArrowDown' && ci < kids.length - 1) setChild(kids[ci + 1].id)
      else if (e.key === 'ArrowLeft' && yi > 0) setYear(ys[yi - 1].id)
      else if (e.key === 'ArrowRight' && yi < ys.length - 1) setYear(ys[yi + 1].id)
      else return
      e.preventDefault(); bump(); return
    }
    if ((e.key === '?' || (e.code === 'Slash' && e.shiftKey)) && !e.metaKey && !e.altKey && !e.ctrlKey) { e.preventDefault(); help = true; return }
    if (e.metaKey || e.altKey || e.ctrlKey || e.shiftKey) return
    if (route.path === '/week') return // в таблице недели свои клавиши
    if (e.code === 'KeyN' && isParent() && !isArchive()) { e.preventDefault(); ui.sheet = null; navigate('/'); ui.focusQuick = Date.now() }
    else if (e.code === 'KeyK') navigate('/')
    else if (e.code === 'KeyD' && isParent()) navigate('/week')
    else if (e.code === 'KeyF') navigate('/analytics')
  }
</script>

<svelte:window onkeydown={key} />
<div class="z-app desktop">
  <aside class="z-side">
    <div class="z-side__brand"><Logo size={28} />Школьный дневник</div>
    <ContextSwitch box />
    <nav class="z-nav" aria-label="Разделы">
      <a href="/" use:link aria-current={cur('/')}><Icon name="list" />Лента</a>
      {#if isParent()}<a href="/week" use:link aria-current={cur('/week')}><Icon name="calendar" />Ввод за неделю</a>{/if}
      <a href="/analytics" use:link aria-current={cur('/analytics')}><Icon name="bar-chart" />Аналитика</a>
      <a href="/payouts" use:link aria-current={cur('/payouts')}><Icon name="wallet" />Выплаты</a>
    </nav>
    {#if isParent()}
      <div class="z-label" style="padding:0 12px;margin-bottom:-8px">Управление</div>
      <nav class="z-nav" aria-label="Управление">
        <a href="/catalogs" use:link aria-current={cur('/catalogs')}><Icon name="book" />Справочники</a>
        <a href="/family" use:link aria-current={cur('/family')}><Icon name="users" />Семья и доступ</a>
        {#if isAdmin()}<a href="/backups" use:link aria-current={cur('/backups')}><Icon name="shield" />Резервные копии</a>{/if}
        <a href="/years" use:link aria-current={cur('/years')}><Icon name="calendar" />Учебные годы</a>
        <a href="/settings" use:link aria-current={cur('/settings')}><Icon name="more" />Настройки</a>
      </nav>
    {:else}
      <nav class="z-nav" aria-label="Управление"><a href="/settings" use:link aria-current={cur('/settings')}><Icon name="more" />Настройки</a></nav>
    {/if}
    <div style="flex:1"></div>
    {#if isParent() && !isArchive()}
      <button class="z-btn z-btn--primary" onclick={() => { navigate('/'); ui.sheet = null; ui.focusQuick = Date.now() }}><Icon name="plus" />Новая оценка</button>
    {/if}
    <div class="side-foot">
      <a class="side-user" href="/settings" use:link style="text-decoration:none;color:var(--ink)">
        <span class="avatar-sm">{app.me.name[0]}</span>
        <div style="display:flex;flex-direction:column"><span style="font:500 14px/18px var(--font-sans)">{app.me.name}</span><span class="z-caption" style="font-size:12px">{ROLES[app.me.role]}</span></div>
      </a>
      <button class="z-iconbtn" aria-label="Клавиши" title="Клавиши (?)" onclick={() => (help = true)}><Icon name="help" /></button>
    </div>
  </aside>
  <div class="z-content">
    {#if isArchive() && !route.path.match(/^\/(catalogs|family|backups|years|settings|audit)/)}
      <div class="z-archive" style="border-radius:var(--radius-md)"><Icon name="history" /><span style="flex:1">Архив {yearShort(y?.name)} учебного года — только просмотр. Год шёл с {longDate(y.start_date)} по {longDate(y.end_date)}.</span><button class="z-btn z-btn--ghost" style="min-height:32px;padding:0 8px" onclick={() => { setYear(app.catalog.years.find((x) => x.start_date <= app.catalog.today && app.catalog.today <= x.end_date)?.id ?? app.yearId); bump() }}>К текущему году</button></div>
    {/if}
    {@render children()}
  </div>
</div>
{#if help}<ShortcutsHelp onclose={() => (help = false)} />{/if}
