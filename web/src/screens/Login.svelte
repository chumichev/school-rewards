<script>
  import Logo from '../components/Logo.svelte'
  import { api } from '../lib/api.js'
  import { signedIn, navigate } from '../lib/state.svelte.js'
  let login = $state('')
  let password = $state('')
  let error = $state('')
  let busy = $state(false)
  async function submit(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const me = await api('POST', '/api/auth/login', { login: login.trim(), password }, { allow401: true })
      await signedIn(me)
      navigate('/', true)
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<form class="auth" onsubmit={submit}>
  <div style="display:flex;flex-direction:column;gap:8px">
    <div class="z-brand"><Logo />Школьный дневник</div>
    <h1>Вход</h1>
    <p class="body" style="color:var(--ink-muted)">Взрослые входят по почте и паролю, дети — по логину и PIN.</p>
  </div>
  <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
    <div class="z-field"><label for="lg">Почта или логин</label><input class="z-input" id="lg" autocomplete="username" autocapitalize="none" bind:value={login} required /></div>
    <div class="z-field"><label for="pw">Пароль или PIN</label><input class="z-input" id="pw" type="password" autocomplete="current-password" bind:value={password} required /></div>
  </div>
  {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
  <button class="z-btn z-btn--primary z-btn--block" disabled={busy}>Войти</button>
  <p class="z-caption">Забыли пароль? Попросите администратора семьи прислать ссылку для сброса.</p>
</form>
