<script>
  // Полоса распределения оценок; цвет — только графика, рядом всегда подпись.
  let { d, height = 10 } = $props()
  const total = $derived([5, 4, 3, 2, 1].reduce((s, k) => s + (d?.[k] || 0), 0))
  const label = $derived([5, 4, 3, 2, 1].filter((k) => d?.[k]).map((k) => `${k} — ${d[k]}`).join(' · '))
</script>

<div class="z-dist" role="img" aria-label={label || 'Нет оценок'} style="height:{height}px">
  {#if total}{#each [5, 4, 3, 2, 1] as k}{#if d[k]}<i class="d{k}" style="width:{(d[k] / total) * 100}%"></i>{/if}{/each}{/if}
</div>
