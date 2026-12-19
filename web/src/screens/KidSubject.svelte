<script>
  import GradeChip from '../components/GradeChip.svelte'
  import Amount from '../components/Amount.svelte'
  import KidShell from '../components/KidShell.svelte'
  import { app, today, currentYearId, subject } from '../lib/state.svelte.js'
  import { loadGrades, average } from '../lib/data.js'
  import { compute } from '../lib/money.js'
  import { dec, dayMonth, plural } from '../lib/format.js'
  import { PASS, FAIL, isMark, isPassFail } from '../lib/grades.js'
  let { id } = $props()

  let grades = $state([])
  $effect(() => { void app.version; loadGrades(app.me.id, currentYearId(), { subject_id: id }).then((g) => (grades = g)) })
  const avg = $derived(average(grades))
  // Зачёты: считаем отдельно, в средний балл они не входят.
  const pfs = $derived(grades.filter((g) => isPassFail(g.value)))
  const passN = $derived(pfs.filter((g) => g.value === PASS).length)
  const failing = $derived(pfs[0]?.value === FAIL)
  const low = $derived(app.settings.low_average)
  const words = ['', 'пятёрка', 'пятёрки', 'пятёрок']
  const hint = $derived.by(() => {
    if (avg == null && pfs.length) return failing ? 'Пока не зачёт — пересдашь, и всё получится!' : `Зачёт ${passN} из ${pfs.length} — так держать!`
    if (avg == null) return 'Оценок пока нет — всё впереди!'
    let s = 0, w = 0
    for (const g of grades) if (!g.is_final && isMark(g.value)) { s += g.value * g.school_coef; w += g.school_coef }
    const need = (target) => Math.max(1, Math.ceil((target * w - s) / (5 - target)))
    if (avg < low) {
      const n4 = Math.ceil((low * w - s) / (4 - low))
      if (low < 4 && n4 === 1) return `Чуть-чуть до ${dec(low)} — одна четвёрка, и ты там!`
      const n = need(low)
      return `До ${dec(low)} — ${n} ${plural(n, 'пятёрка', 'пятёрки', 'пятёрок')}, и ты там!`
    }
    if (avg < 4.5) { const n = need(4.5); return `До пятёрки в четверти — ${n} ${plural(n, 'пятёрка', 'пятёрки', 'пятёрок')}. Ты сможешь!` }
    return 'Отлично идёшь — так держать!'
  })
  const wts = $derived(app.catalog.work_types.filter((w) => !w.archived && !w.is_final))
  const cur = $derived(wts.find((w) => w.is_default) || wts[0])
  const test = $derived([...wts].sort((a, b) => b.coef - a.coef)[0])
  const can = $derived.by(() => {
    const t = today()
    const rows = [[5, cur, 'За пятёрку'], [4, cur, 'За четвёрку']]
    if (test && test.id !== cur?.id) rows.push([5, test, `За пятёрку за ${test.name.toLowerCase().replace(/ая$/, 'ую')}`])
    if (pfs.length) rows.push([PASS, cur, 'За зачёт'])
    return rows.map(([v, w, l]) => ({ v, l, n: compute(v, id, w.id, 1, t) }))
  })
</script>

<KidShell title={subject(id)?.name || 'Предмет'} back="/" subjectId={subject(id) ? id : null}>
  <div class="z-card" style="display:flex;align-items:center;gap:16px;padding:20px">
    {#if avg != null}<GradeChip value={avg} text={dec(avg)} style="width:72px;height:72px;font-size:32px;border-radius:var(--radius-lg)" />{:else if pfs.length}<GradeChip value={failing ? FAIL : PASS} style="width:72px;height:72px;border-radius:var(--radius-lg)" />{/if}
    <div style="display:flex;flex-direction:column;gap:4px"><span style="font:700 18px/24px var(--font-display)">{avg == null && pfs.length ? 'Зачёты' : 'Средний балл'}</span><span style="font:500 16px/22px var(--font-sans);color:var(--ink-muted)">{hint}</span></div>
  </div>
  {#if grades.length}
    <div style="display:flex;flex-direction:column;gap:10px">
      <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Последние оценки</h2>
      <div class="z-card" style="display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:8px">
        {#each grades.slice(0, 10) as g (g.id)}<div style="display:flex;flex-direction:column;align-items:center;gap:4px"><GradeChip value={g.value} size="lg" /><span class="z-caption" style="font-size:14px">{dayMonth(g.grade_date)}</span></div>{/each}
      </div>
    </div>
  {/if}
  <div style="display:flex;flex-direction:column;gap:10px">
    <h2 style="margin:0;font:800 20px/26px var(--font-display);padding:0 4px">Сколько можно заработать</h2>
    <div class="z-list">
      {#each can as r}<div class="z-row" style="min-height:64px"><GradeChip value={r.v} size="lg" /><span class="z-row__main" style="font:600 17px/24px var(--font-sans)">{r.l}</span><Amount n={r.n} pill /></div>{/each}
    </div>
  </div>
</KidShell>
