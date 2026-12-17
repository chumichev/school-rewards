<script>
  import { api } from '../lib/api.js'
  import { navigate } from '../lib/state.svelte.js'
  let { token } = $props()
  let password = $state('')
  let error = $state('')
  let done = $state(false)
  async function submit(e) {
    e.preventDefault()
    error = ''
    try {
      await api('POST', `/api/password-reset/${token}`, { password }, { allow401: true })
      done = true
    } catch (err) { error = err.message }
  }
</script>

<form class="auth" onsubmit={submit}>
  <div style="display:flex;flex-direction:column;gap:8px"><span class="z-label">Зачётка</span><h1>Новый пароль</h1></div>
  {#if done}
    <div class="z-notice z-notice--info"><span>Пароль изменён. Войдите с новым паролем.</span></div>
    <button type="button" class="z-btn z-btn--primary z-btn--block" onclick={() => navigate('/login', true)}>Ко входу</button>
  {:else}
    <div class="z-card"><div class="z-field"><label for="pw">Придумайте пароль</label><input class="z-input" id="pw" type="password" autocomplete="new-password" minlength="10" bind:value={password} required /><p class="z-caption">Не короче 10 символов.</p></div></div>
    {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
    <button class="z-btn z-btn--primary z-btn--block">Сохранить пароль</button>
  {/if}
</form>
