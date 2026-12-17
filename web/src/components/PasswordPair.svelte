<script>
  // Новый пароль + повтор: защищает от опечатки при вводе вслепую.
  // ok = пароль достаточно длинный и оба поля совпадают.
  let { password = $bindable(''), ok = $bindable(false), id = 'pw', label = 'Придумайте пароль', min = 10 } = $props()
  let confirm = $state('')
  let left = $state(false)
  // Пока человек печатает повтор, не ругаемся: ошибка — после ухода из поля
  // или когда повтор уже не короче пароля. До этого просто неактивна кнопка.
  const mismatch = $derived(confirm.length > 0 && confirm !== password && (left || confirm.length >= password.length))
  $effect(() => { ok = password.length >= min && confirm === password })
  $effect(() => { if (password === '') { confirm = ''; left = false } })
</script>

<div class="z-field"><label for={id}>{label}</label><input class="z-input" {id} type="password" autocomplete="new-password" minlength={min} bind:value={password} required /><p class="z-caption">Не короче {min} символов.</p></div>
<div class="z-field"><label for="{id}-2">Повторите пароль</label><input class="z-input" id="{id}-2" type="password" autocomplete="new-password" bind:value={confirm} onblur={() => (left = true)} required aria-invalid={mismatch} aria-describedby={mismatch ? `${id}-2-err` : undefined} />{#if mismatch}<p class="z-caption z-caption--error" id="{id}-2-err" role="alert">Пароли не совпадают</p>{/if}</div>
