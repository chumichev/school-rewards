<script>
  // «Начислено и удержано» по месяцам: столбцы расходятся от нуля, одна ось.
  // Будущие месяцы — пунктир на нулевой линии; значения подписаны только у текущего месяца.
  import { group, signed } from '../lib/format.js'
  // months: [{ key, label, plus, minus, future?, current? }]
  let { months = [], w: wProp = 420, h = 240, currency = '' } = $props()
  let cw = $state(0)
  const w = $derived(cw || wProp)
  const padX = 8, top = 22, bot = 24
  let hover = $state(null)

  const geo = $derived.by(() => {
    const hi = Math.max(1, ...months.map((m) => m.plus || 0))
    const lo = Math.max(1, ...months.map((m) => -(m.minus || 0)))
    const nice = (v) => { const p = 10 ** Math.floor(Math.log10(v)); const f = v / p; return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * p }
    const up = nice(hi), down = lo > 0 ? nice(lo) : 0
    const plotH = h - top - bot
    const k = plotH / (up + down)
    const y0 = top + up * k
    const slot = (w - 2 * padX) / Math.max(1, months.length)
    const bw = Math.min(26, slot * 0.58)
    return { up, down, k, y0, slot, bw, ticks: [up, 0, -down].filter((v, i, a) => a.indexOf(v) === i) }
  })
  const x = (i) => padX + geo.slot * i + geo.slot / 2
  const tip = $derived(hover != null ? months[hover] : null)
</script>

<div style="position:relative" bind:clientWidth={cw}>
  <svg viewBox="0 0 {w} {h}" width="100%" role="img" aria-label="Начислено и удержано по месяцам" style="display:block">
    {#each geo.ticks as t}
      <path d="M0 {geo.y0 - t * geo.k}H{w}" stroke={t === 0 ? 'var(--line-strong)' : 'var(--line)'} stroke-width="1" />
    {/each}
    {#each months as m, i}
      {#if m.future}
        <path d="M{x(i) - geo.bw / 2} {geo.y0}H{x(i) + geo.bw / 2}" stroke="var(--line-strong)" stroke-width="2" stroke-dasharray="3 3" />
      {:else}
        {#if m.plus > 0}<rect x={x(i) - geo.bw / 2} y={geo.y0 - m.plus * geo.k} width={geo.bw} height={m.plus * geo.k - 1} rx="4" fill="var(--plus)" />{/if}
        {#if m.minus < 0}<rect x={x(i) - geo.bw / 2} y={geo.y0 + 1} width={geo.bw} height={-m.minus * geo.k - 1} rx="4" fill="var(--minus)" />{/if}
        {#if m.current}
          <text x={x(i)} y={geo.y0 - m.plus * geo.k - 5} text-anchor="middle" font-size="11" font-weight="700" fill="var(--plus)">{m.plus ? group(m.plus) : ''}</text>
          {#if m.minus < 0}<text x={x(i)} y={geo.y0 - m.minus * geo.k + 13} text-anchor="middle" font-size="11" font-weight="700" fill="var(--minus)">{signed(m.minus)}</text>{/if}
        {/if}
      {/if}
      <text x={x(i)} y={h - 7} text-anchor="middle" font-size="11" font-weight={m.current ? 800 : 500} fill={m.current ? 'var(--ink)' : 'var(--ink-muted)'}>{m.label}</text>
      <rect x={x(i) - geo.slot / 2} y="0" width={geo.slot} height={h} fill="transparent" role="presentation" onpointerenter={() => (hover = m.future ? null : i)} onpointerleave={() => (hover = null)} />
    {/each}
  </svg>
  {#if tip}
    <div class="z-card" style="position:absolute;left:{Math.min(Math.max(x(hover) / w * 100, 22), 78)}%;top:0;transform:translateX(-50%);padding:var(--space-2) var(--space-3);font:500 13px/18px var(--font-sans);white-space:nowrap;pointer-events:none;z-index:2">
      <b>{tip.full}</b>: <span style="color:var(--plus)">{signed(tip.plus)}</span> · <span style="color:var(--minus)">{signed(tip.minus)}</span>{currency ? ' ' + currency : ''}
    </div>
  {/if}
</div>
