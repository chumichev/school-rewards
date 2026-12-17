<script>
  import { money } from '../lib/state.svelte.js'
  // n — сумма; neutral — выплаты (без цвета), pill — бейдж.
  let { n, neutral = false, pill = false, sign = true, style = '' } = $props()
</script>

<span class="z-amount {!neutral && n > 0 ? 'z-amount--plus' : ''} {!neutral && n < 0 ? 'z-amount--minus' : ''} {pill ? 'z-amount--pill' : ''}" {style}>{money(n, sign)}</span>
