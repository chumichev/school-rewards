<script>
  // Выпадающий список (DS .z-select + .z-menu): значение с коэффициентом в <small>,
  // галочка у выбранного, стрелки / Enter / Esc.
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'

  // options: [{ id, label, small? }]; display — своя подпись значения (например, введённый коэффициент)
  let { options, value, onchange, label = '', display = null } = $props()
  let btn = $state(null)
  let open = $state(false)
  let items = $state([])
  const cur = $derived(options.find((o) => o.id === value))

  async function toggle() {
    open = !open
    if (open) { await Promise.resolve(); setTimeout(() => (items[Math.max(0, options.findIndex((o) => o.id === value))] || items[0])?.focus(), 0) }
  }
  function pick(o) { open = false; btn?.focus(); onchange?.(o.id) }
  function nav(e) {
    const i = items.indexOf(document.activeElement)
    if (e.key === 'ArrowDown') { e.preventDefault(); items[Math.min(items.length - 1, i + 1)]?.focus() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); items[Math.max(0, i - 1)]?.focus() }
  }
  function triggerKey(e) { if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && !open) { e.preventDefault(); toggle() } }
</script>

<button type="button" class="z-select" bind:this={btn} aria-haspopup="listbox" aria-expanded={open} aria-label={label} onclick={toggle} onkeydown={triggerKey}>
  <span class="z-select__value">{display ?? cur?.label ?? ''}{#if display == null && cur?.small}<small>{cur.small}</small>{/if}</span>
  <Icon name="chevron-down" />
</button>
{#if open}
  <Menu anchor={btn} onclose={() => (open = false)} onkeydown={nav}>
    <div role="listbox" aria-label={label} style="display:contents">
      {#each options as o, i (o.id)}
        <button type="button" class="z-menu__item" role="option" aria-selected={o.id === value} bind:this={items[i]} onclick={() => pick(o)}>
          <span class="z-menu__label">{o.label}</span>{#if o.small}<small>{o.small}</small>{/if}
          {#if o.id === value}<Icon name="check" size={18} style="color:var(--brand)" />{/if}
        </button>
      {/each}
    </div>
  </Menu>
{/if}
