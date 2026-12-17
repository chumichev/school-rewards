<script>
  // Остаток к выплате по неделям: линия brand, выплаты — светлые точки.
  import { dayMonth, addDays, localISO } from '../lib/format.js'
  let { points = [], w = 600, h = 150, today } = $props()
  const pad = 8
  const geo = $derived.by(() => {
    if (points.length < 2) return null
    const vals = points.map((p) => p.remaining)
    let lo = Math.min(0, ...vals), hi = Math.max(...vals)
    if (hi === lo) hi = lo + 1
    const x = (i) => pad + (i * (w - 2 * pad)) / (points.length - 1)
    const y = (v) => h - 10 - ((v - lo) * (h - 20)) / (hi - lo)
    const d = points.map((p, i) => (i ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(p.remaining).toFixed(1)).join(' ')
    const pays = []
    for (let i = 1; i < points.length; i++) if (points[i].paid > points[i - 1].paid) pays.push({ cx: x(i), cy: y(points[i].remaining), date: points[i].week_start })
    const zero = lo < 0 ? y(0) : null
    return { d, pays, last: { cx: x(points.length - 1), cy: y(vals[vals.length - 1]) }, zero }
  })
  const labels = $derived.by(() => {
    if (points.length < 2) return []
    const out = [dayMonth(points[0].week_start)]
    if (geo?.pays.length) out.push('Выплата ' + dayMonth(geo.pays[geo.pays.length - 1].date))
    else if (points.length > 4) out.push(dayMonth(points[Math.floor(points.length / 2)].week_start))
    const lastWeek = points[points.length - 1].week_start
    const now = localISO(new Date())
    out.push(now >= lastWeek && now < addDays(lastWeek, 7) ? 'Сегодня' : dayMonth(lastWeek))
    return out
  })
</script>

{#if geo}
  <svg class="chart" viewBox="0 0 {w} {h}" role="img" aria-label="Остаток к выплате по неделям">
    <path d="M0 {h - 10}H{w}M0 {(h - 10 + 10) / 2}H{w}M0 10H{w}" stroke="var(--line)" stroke-width="1" />
    {#if geo.zero != null}<path d="M0 {geo.zero}H{w}" stroke="var(--line-strong)" stroke-width="1" stroke-dasharray="4 4" />{/if}
    <path d={geo.d} fill="none" stroke="var(--brand)" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round" />
    {#each geo.pays as p}<circle cx={p.cx} cy={p.cy} r="4.5" fill="var(--surface)" stroke="var(--ink-muted)" stroke-width="2" />{/each}
    <circle cx={geo.last.cx} cy={geo.last.cy} r="5" fill="var(--brand)" />
  </svg>
  <div style="display:flex;justify-content:space-between" class="z-caption">{#each labels as l}<span>{l}</span>{/each}</div>
{:else}
  <div class="z-caption">Пока мало данных для графика.</div>
{/if}
