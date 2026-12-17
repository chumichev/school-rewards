<script>
  import { get, api, patch } from '../lib/api.js'
  import { signedIn, navigate } from '../lib/state.svelte.js'
  import { ROLES } from '../lib/labels.js'
  let { token } = $props()
  let info = $state(null)
  let error = $state('')
  let name = $state('')
  let password = $state('')
  let busy = $state(false)
  const ROLE_TEXT = {
    observer: 'Роль — наблюдатель: вы будете видеть оценки, награды и аналитику, без возможности что-то менять.',
    parent: 'Роль — родитель: вы сможете вносить оценки и выплаты и менять настройки.',
    admin: 'Роль — администратор: полный доступ, включая пользователей и резервные копии.',
    child: 'Здесь видно твои оценки, баланс и подсказки, что подтянуть.',
  }
  $effect(() => {
    get(`/api/invite-tokens/${token}`).then((r) => { info = r; name = r.name || '' }).catch((e) => (error = e.message))
  })
  async function submit(e) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const me = await api('POST', `/api/invite-tokens/${token}`, { password }, { allow401: true })
      await signedIn(me)
      if (name.trim() && name.trim() !== me.user.name) await patch('/api/auth/me', { name: name.trim() })
      navigate('/', true)
      location.reload()
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<form class="auth" onsubmit={submit}>
  <div style="display:flex;flex-direction:column;gap:8px">
    <span class="z-label">Приглашение</span>
    <h1>Вас приглашают в Зачётку</h1>
    {#if info}<p class="body" style="color:var(--ink-muted)">{ROLE_TEXT[info.role] || ROLES[info.role]}</p>{/if}
  </div>
  {#if info}
    <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
      <div class="z-field"><label for="nm">Как вас называть</label><input class="z-input" id="nm" bind:value={name} /></div>
      <div class="z-field"><label for="em">Email</label><input class="z-input" id="em" value={info.email} readonly style="background:var(--surface-sunken)" /></div>
      <div class="z-field"><label for="pw">Придумайте пароль</label><input class="z-input" id="pw" type="password" autocomplete="new-password" minlength="10" bind:value={password} required /><p class="z-caption">Не короче 10 символов.</p></div>
    </div>
  {/if}
  {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
  <div style="flex:1"></div>
  {#if info}<button class="z-btn z-btn--primary z-btn--block" disabled={busy}>Принять и войти</button>{/if}
</form>
