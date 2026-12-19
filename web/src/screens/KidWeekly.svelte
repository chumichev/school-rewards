<script>
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import SubjectMark from '../components/SubjectMark.svelte'
  import KidShell from '../components/KidShell.svelte'
  import { app, link, today, currentYearId, subject } from '../lib/state.svelte.js'
  import { loadKid } from '../lib/kid.js'
  import { subjectChip, passText } from '../lib/kid.js'
  import { weekStart, average } from '../lib/data.js'
  import { dec, delta, signed, parse, addDays, plural } from '../lib/format.js'

  let d = $state(null)
  $effect(() => { void app.version; loadKid(app.me.id, currentYearId(), today()).then((r) => (d = r)) })
  const MON = ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря']
  const ws = weekStart(today())
  const range = (() => { const a = parse(ws), b = parse(addDays(ws, 4)); return `${a.getUTCDate()}${a.getUTCMonth() === b.getUTCMonth() ? '' : ' ' + MON[a.getUTCMonth()]}–${b.getUTCDate()} ${MON[b.getUTCMonth()]}` })()
  const fives = $derived(d ? d.week.filter((g) => g.value === 5).length : 0)
  const NUM = ['ни одной', 'одна', 'две', 'три', 'четыре']
  const good = $derived((d?.subjects || []).filter((s) => !s.pull && ((s.trend ?? 0) > 0.05 || s.avg >= 4.5 || (s.avg == null && s.pf > 0)) && d.week.some((g) => g.subject_id === s.id)))
  const pull = $derived((d?.subjects || []).filter((s) => s.pull))
  const name = (id) => subject(id)?.name || '—'
</script>

<KidShell title="Итоги недели" back="/">
  <div class="z-kid-hero">
    <div style="font:500 16px/22px var(--font-sans);color:var(--coin-ink)">Заработано за {range}</div>
    <div class="z-kid-hero__value" style="color:{d?.weekSum >= 0 ? 'var(--plus)' : 'var(--ink)'}">{d ? signed(d.weekSum) : '—'} <span class="z-coin" aria-hidden="true"></span></div>
    {#if d}<div style="font:500 16px/22px var(--font-sans);color:var(--ink)">{d.week.length} {plural(d.week.length, 'оценка', 'оценки', 'оценок')}{d.week.length ? ', из них ' + (fives < 5 ? NUM[fives] : fives) + ' ' + plural(fives, 'пятёрка', 'пятёрки', 'пятёрок') : ''}</div>{/if}
  </div>
  {#if good.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Молодец!</h2>
      {#each good as s (s.id)}<a class="z-kid-subject" href="/subject/{s.id}" use:link style="text-decoration:none;color:var(--ink)"><SubjectMark id={s.id} size="lg" /><span style="flex:1;display:flex;flex-direction:column;gap:2px;min-width:0"><span class="z-kid-subject__name">{name(s.id)}</span>{#if s.avg == null}<span class="z-trend z-trend--up" style="font-size:15px">{passText(s)}</span>{:else if s.trend > 0.05}<span class="z-trend z-trend--up" style="font-size:15px"><Icon name="trending-up" size={18} />{delta(s.trend)}</span>{/if}</span><GradeChip {...subjectChip(s)} style="width:auto;min-width:44px;padding:0 6px" /></a>{/each}
    </div>
  {/if}
  {#if pull.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Давай подтянем</h2>
      {#each pull as s (s.id)}<a class="z-kid-subject" href="/subject/{s.id}" use:link style="text-decoration:none;color:var(--ink)"><SubjectMark id={s.id} size="lg" /><span style="flex:1;display:flex;flex-direction:column;gap:2px;min-width:0"><span class="z-kid-subject__name">{name(s.id)}</span><span class="z-trend z-trend--down" style="font-size:15px"><Icon name="trending-down" size={18} />{!s.attention ? 'пока не зачёт' : s.attention.dropped && s.attention.previous_average != null ? 'было ' + dec(s.attention.previous_average) : 'ниже ' + dec(s.attention.threshold)}</span></span><GradeChip {...subjectChip(s)} style="width:auto;min-width:44px;padding:0 6px" /></a>{/each}
    </div>
  {/if}
  {#if d && !good.length && !pull.length}<div class="z-card empty">Ровная неделя — так держать!</div>{/if}
  <a class="z-btn z-btn--primary z-btn--block" href="/" use:link style="min-height:56px;font-size:17px">Понятно!</a>
</KidShell>
