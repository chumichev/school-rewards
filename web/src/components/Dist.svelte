<script>
  // Полоса распределения оценок; цвет — только графика, рядом всегда подпись.
  // Если у предмета только зачёты и не зачёты, полоса собирается из них.
  let { d, height = 10 } = $props()
  const marks = $derived([5, 4, 3, 2, 1].reduce((s, k) => s + (d?.[k] || 0), 0))
  const segs = $derived(marks ? [5, 4, 3, 2, 1].map((k) => ['d' + k, d?.[k] || 0]) : [['dp', d?.pass || 0], ['df', d?.fail || 0]])
  const total = $derived(segs.reduce((s, x) => s + x[1], 0))
  const label = $derived(marks ? [5, 4, 3, 2, 1].filter((k) => d?.[k]).map((k) => `${k} — ${d[k]}`).join(' · ') : [d?.pass && `зачёт — ${d.pass}`, d?.fail && `не зачёт — ${d.fail}`].filter(Boolean).join(' · '))
</script>

<div class="z-dist" role="img" aria-label={label || 'Нет оценок'} style="height:{height}px">
  {#if total}{#each segs as [c, n]}{#if n}<i class={c} style="width:{(n / total) * 100}%"></i>{/if}{/each}{/if}
</div>
