<script>
  // Главная ребёнка: баланс, что подтянуть, предметы, последние оценки. Без формул.
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import SubjectMark from '../components/SubjectMark.svelte'
  import Amount from '../components/Amount.svelte'
  import KidShell from '../components/KidShell.svelte'
  import { app, link, today, currentYearId, subject, money } from '../lib/state.svelte.js'
  import { loadKid, subjectChip, passText } from '../lib/kid.js'
  import { dec, group, signed, relShort } from '../lib/format.js'

  let d = $state(null)
  $effect(() => { void app.version; loadKid(app.me.id, currentYearId(), today()).then((r) => (d = r)) })

  const name = (id) => subject(id)?.name || '—'
  const pull = $derived((d?.subjects || []).filter((s) => s.pull).sort((a, b) => (a.avg ?? 0) - (b.avg ?? 0)))
  const rest = $derived((d?.subjects || []).filter((s) => !s.pull).sort((a, b) => (subject(a.id)?.sort_order ?? 0) - (subject(b.id)?.sort_order ?? 0)))
  const recent = $derived((d?.grades || []).slice(0, 5))
  const mood = (s) => (s.trend != null && s.trend > 0.05 ? ['z-trend--up', 'trending-up', 'Молодец'] : ['z-trend--flat', 'minus', 'Держишь'])
</script>

<KidShell title="Привет, {app.me.name}!">
  <div class="z-kid-hero">
    <div style="font:500 16px/22px var(--font-sans);color:var(--coin-ink)">У тебя сейчас</div>
    <div class="z-kid-hero__value">{d ? group(d.balance.remaining) : '—'} <span class="z-coin" aria-hidden="true"></span></div>
    {#if d}<div style="font:600 17px/24px var(--font-sans);color:{d.weekSum >= 0 ? 'var(--plus)' : 'var(--ink-muted)'}">{d.weekSum ? signed(d.weekSum) + ' за эту неделю' : 'На этой неделе оценок ещё нет'}</div>{/if}
  </div>
  {#if pull.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Давай подтянем</h2>
      {#each pull as s (s.id)}
        <a class="z-kid-subject" href="/subject/{s.id}" use:link style="text-decoration:none;color:var(--ink)"><SubjectMark id={s.id} size="lg" /><span style="flex:1;display:flex;flex-direction:column;gap:2px;min-width:0"><span class="z-kid-subject__name">{name(s.id)}</span><span class="z-trend z-trend--down" style="font-size:15px"><Icon name="trending-down" size={18} />{s.failing && s.avg == null ? 'Пока не зачёт' : 'Подтянем'}</span></span><GradeChip {...subjectChip(s)} style="width:auto;min-width:44px;padding:0 6px" /></a>
      {/each}
    </div>
  {/if}
  {#if rest.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Мои предметы</h2>
      {#each rest as s (s.id)}
        {@const [cls, ic, word] = mood(s)}
        <a class="z-kid-subject" href="/subject/{s.id}" use:link style="text-decoration:none;color:var(--ink)"><SubjectMark id={s.id} size="lg" /><span style="flex:1;display:flex;flex-direction:column;gap:2px;min-width:0"><span class="z-kid-subject__name">{name(s.id)}</span>{#if s.avg == null}<span class="z-trend z-trend--up" style="font-size:15px">{passText(s)}</span>{:else}<span class="z-trend {cls}" style="font-size:15px"><Icon name={ic} size={18} />{word}</span>{/if}</span><GradeChip {...subjectChip(s)} style="width:auto;min-width:44px;padding:0 6px" /></a>
      {/each}
    </div>
  {/if}
  {#if recent.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Последние оценки</h2>
      <div class="z-list">
        {#each recent as g (g.id)}
          <div class="z-row" style="min-height:64px"><GradeChip value={g.value} size="lg" /><div class="z-row__main"><span class="z-row__title" style="font:700 18px/24px var(--font-display)">{g.subject_name}</span><span class="z-caption" style="font-size:15px">{relShort(g.grade_date, today())}{g.work_type_id !== app.catalog.work_types.find((w) => w.is_default)?.id ? ' · ' + g.work_type_name.toLowerCase() : ''}</span></div><Amount n={g.amount} pill /></div>
        {/each}
      </div>
    </div>
  {:else if d}
    <div class="z-card empty">Оценок пока нет. Как только родители их внесут, они появятся здесь.</div>
  {/if}
  <a href="/settings" use:link class="z-btn z-btn--ghost" style="align-self:center">Настройки</a>
</KidShell>
