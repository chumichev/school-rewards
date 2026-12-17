<script>
  // Семья и доступ: дети, взрослые, приглашения по почте.
  import Icon from '../components/Icon.svelte'
  import Page from '../components/Page.svelte'
  import { app, toast, bump, reloadCore, isAdmin, isParent, avatarStyle } from '../lib/state.svelte.js'
  import { get, post, patch, del } from '../lib/api.js'
  import { dayMonth, localISO } from '../lib/format.js'
  import { ROLES } from '../lib/labels.js'

  let users = $state([])
  let invites = $state([])
  let edit = $state(null) // { kind: 'invite' | 'child' | 'user', user? }
  let f = $state({})
  let error = $state('')
  let link = $state('')

  async function load() {
    users = await get('/api/users')
    if (isAdmin()) invites = (await get('/api/invites')).filter((i) => i.status === 'pending')
  }
  $effect(() => { void app.version; load() })

  const kids = $derived(users.filter((u) => u.role === 'child'))
  const adults = $derived(users.filter((u) => u.role !== 'child'))
  const kidName = (id) => users.find((u) => u.id === id)?.name

  function open(kind, user = null) {
    error = ''; link = ''
    edit = { kind, user }
    if (kind === 'invite') f = { email: '', name: '', role: 'observer', child_ids: kids.map((k) => k.id) }
    else if (kind === 'child') f = { name: '', login: '', pin: '', email: '' }
    else f = { name: user.name, role: user.role, child_ids: user.child_ids || [], pin: '', email: user.email || '', login: user.login || '', disabled: user.disabled }
  }
  const toggleKid = (id) => (f.child_ids = f.child_ids.includes(id) ? f.child_ids.filter((x) => x !== id) : [...f.child_ids, id])

  async function save() {
    error = ''
    try {
      if (edit.kind === 'invite') {
        const r = await post('/api/invites', { email: f.email.trim(), name: f.name.trim(), role: f.role, child_ids: f.role === 'observer' ? f.child_ids : [] })
        if (r.emailed) { toast('Приглашение отправлено'); edit = null }
        else { link = r.link; error = r.mail_error ? 'Письмо не ушло: ' + r.mail_error + '. Передайте ссылку сами.' : 'Почта не настроена. Передайте ссылку сами.' }
      } else if (edit.kind === 'child') {
        await post('/api/children', { name: f.name.trim(), login: f.login.trim(), pin: f.pin, email: f.email.trim() })
        toast('Ребёнок добавлен'); edit = null
        await reloadCore()
      } else {
        const p = { name: f.name.trim() }
        if (edit.user.role === 'child') { if (f.pin) p.pin = f.pin; p.login = f.login.trim(); p.email = f.email.trim() }
        else if (isAdmin() && edit.user.id !== app.me.id) { p.role = f.role; if (f.role === 'observer') p.child_ids = f.child_ids }
        await patch(`/api/users/${edit.user.id}`, p)
        toast('Сохранено'); edit = null
        await reloadCore()
      }
      bump()
    } catch (e) { error = e.message }
  }
  async function resend(inv) {
    try { const r = await post(`/api/invites/${inv.id}/resend`); toast(r.emailed ? 'Письмо отправлено ещё раз' : 'Новая ссылка готова'); if (!r.emailed) { edit = { kind: 'link' }; link = r.link } load() } catch (e) { toast(e.message) }
  }
  async function revoke(inv) { try { await del(`/api/invites/${inv.id}`); toast('Приглашение отозвано'); load() } catch (e) { toast(e.message) } }
  async function reset() {
    try { const r = await post(`/api/users/${edit.user.id}/password-reset`); link = r.emailed ? '' : r.link; toast(r.emailed ? 'Ссылка для сброса отправлена' : 'Ссылка для сброса готова') } catch (e) { error = e.message }
  }
  async function toggleDisabled() {
    try { await patch(`/api/users/${edit.user.id}`, { disabled: !edit.user.disabled }); toast(edit.user.disabled ? 'Доступ возвращён' : 'Доступ закрыт'); edit = null; load() } catch (e) { error = e.message }
  }
  const title = $derived(!edit ? '' : edit.kind === 'invite' ? 'Приглашение' : edit.kind === 'child' ? 'Новый ребёнок' : edit.kind === 'link' ? 'Ссылка' : edit.user.name)
  const ROLE_HINT = { observer: 'Наблюдатель видит ленту, баланс и аналитику, но ничего не меняет. Подходит бабушкам и дедушкам.', parent: 'Родитель вносит оценки и выплаты и меняет справочники.', admin: 'Администратор — как родитель, плюс доступ, почта и резервные копии.' }
  const chipH = $derived(app.desktop ? 'min-height:36px' : '')
  async function copy() { try { await navigator.clipboard.writeText(link); toast('Ссылка скопирована') } catch {} }
</script>

{#snippet person(u)}
  <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" disabled={!isParent()} onclick={() => open('user', u)}>
    <span class="avatar-md" style={u.role === 'child' ? avatarStyle(u.id) : 'background:var(--brand-soft);color:var(--brand-strong)'}>{u.name[0]}</span>
    <div class="z-row__main"><span class="z-row__title">{u.name}{u.id === app.me.id ? ' (вы)' : ''}</span><span class="z-caption">{u.role === 'child' ? (u.email ? 'свой email' + (u.notify_email ? ', уведомления письмом' : '') : 'вход по логину ' + (u.login || '') + ' и PIN') : ROLES[u.role] + (u.email ? ' · ' + u.email : '')}{u.role === 'observer' && u.child_ids?.length ? ' · ' + u.child_ids.map(kidName).join(', ') : ''}{u.disabled ? ' · доступ закрыт' : ''}</span></div>
    <div class="z-row__end"><Icon name="chevron-right" size={18} /></div>
  </button>
{/snippet}

{#snippet actions()}
  {#if isAdmin()}<button class="z-btn z-btn--primary {app.desktop ? '' : 'z-btn--block'}" onclick={() => open('invite')}><Icon name="mail" />Пригласить</button>{/if}
{/snippet}

{#snippet panel()}
  {#if edit.kind === 'link'}
    <p class="body" style="margin:0">Передайте ссылку человеку любым удобным способом. Она работает один раз.</p>
    <input class="z-input" readonly value={link} onfocus={(e) => e.target.select()} />
    <button class="z-btn z-btn--primary z-btn--block" onclick={copy}>Скопировать</button>
  {:else if edit.kind === 'invite'}
    <div class="z-field"><label for="iv-em">Email</label><input class="z-input" id="iv-em" type="email" bind:value={f.email} /></div>
    <div class="z-field"><label for="iv-nm">Имя <span class="z-caption">необязательно</span></label><input class="z-input" id="iv-nm" bind:value={f.name} placeholder="Например: Дедушка Коля" /></div>
    <div class="m-section"><div class="z-label">Роль</div>
      <div class="z-chips">{#each [['parent', 'Родитель'], ['observer', 'Наблюдатель'], ['admin', 'Администратор']] as [r, n]}<button class="z-chip" style={chipH} aria-pressed={f.role === r} onclick={() => (f.role = r)}>{n}</button>{/each}</div>
      <p class="z-caption" style="margin:0">{ROLE_HINT[f.role]}</p>
    </div>
    {#if f.role === 'observer' && kids.length > 1}
      <div class="m-section"><div class="z-label">Кого видит</div><div class="z-chips">{#each kids as k (k.id)}<button class="z-chip" style={chipH} aria-pressed={f.child_ids.includes(k.id)} onclick={() => toggleKid(k.id)}>{k.name}</button>{/each}</div></div>
    {/if}
    {#if link}<input class="z-input" readonly value={link} onfocus={(e) => e.target.select()} /><button class="z-btn z-btn--secondary" onclick={copy}>Скопировать ссылку</button>{/if}
    {#if error}<div class="z-notice z-notice--warn"><span>{error}</span></div>{:else}<div class="z-notice z-notice--info"><Icon name="info" /><span>Отправим письмо со ссылкой. Ссылка действует 7 дней и работает один раз.</span></div>{/if}
    {#if !link}<button class="z-btn z-btn--primary z-btn--block" disabled={!/.+@.+/.test(f.email)} onclick={save}>Отправить приглашение</button>{/if}
  {:else if edit.kind === 'child'}
    <div class="z-field"><label for="ch-nm">Имя</label><input class="z-input" id="ch-nm" bind:value={f.name} /></div>
    <div class="form-grid2">
      <div class="z-field"><label for="ch-lg">Логин</label><input class="z-input" id="ch-lg" autocapitalize="none" bind:value={f.login} /></div>
      <div class="z-field"><label for="ch-pin">PIN</label><input class="z-input z-num" id="ch-pin" inputmode="numeric" maxlength="8" bind:value={f.pin} /></div>
    </div>
    <div class="z-field"><label for="ch-em">Email <span class="z-caption">для старших, необязательно</span></label><input class="z-input" id="ch-em" type="email" bind:value={f.email} /></div>
    {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
    <button class="z-btn z-btn--primary z-btn--block" onclick={save}>Добавить</button>
  {:else}
    <div class="z-field"><label for="us-nm">Имя</label><input class="z-input" id="us-nm" bind:value={f.name} /></div>
    {#if edit.user.role === 'child'}
      <div class="form-grid2">
        <div class="z-field"><label for="us-lg">Логин</label><input class="z-input" id="us-lg" bind:value={f.login} /></div>
        <div class="z-field"><label for="us-pin">Новый PIN</label><input class="z-input z-num" id="us-pin" inputmode="numeric" maxlength="8" bind:value={f.pin} placeholder="не менять" /></div>
      </div>
      <div class="z-field"><label for="us-em">Email <span class="z-caption">необязательно</span></label><input class="z-input" id="us-em" type="email" bind:value={f.email} /></div>
    {:else if isAdmin() && edit.user.id !== app.me.id}
      <div class="m-section"><div class="z-label">Роль</div><div class="z-chips">{#each [['parent', 'Родитель'], ['observer', 'Наблюдатель'], ['admin', 'Администратор']] as [r, n]}<button class="z-chip" style={chipH} aria-pressed={f.role === r} onclick={() => (f.role = r)}>{n}</button>{/each}</div></div>
      {#if f.role === 'observer'}<div class="m-section"><div class="z-label">Кого видит</div><div class="z-chips">{#each kids as k (k.id)}<button class="z-chip" style={chipH} aria-pressed={f.child_ids.includes(k.id)} onclick={() => toggleKid(k.id)}>{k.name}</button>{/each}</div></div>{/if}
    {/if}
    {#if link}<input class="z-input" readonly value={link} onfocus={(e) => e.target.select()} /><button class="z-btn z-btn--secondary" onclick={copy}>Скопировать ссылку</button>{/if}
    {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
    <button class="z-btn z-btn--primary z-btn--block" onclick={save}>Сохранить</button>
    {#if isAdmin() && edit.user.id !== app.me.id}
      {#if edit.user.role !== 'child' && edit.user.email}<button class="z-btn z-btn--secondary" onclick={reset}><Icon name="key" />Ссылка для сброса пароля</button>{/if}
      <button class="z-btn z-btn--ghost" onclick={toggleDisabled}>{edit.user.disabled ? 'Вернуть доступ' : 'Закрыть доступ'}</button>
    {/if}
  {/if}
{/snippet}

<Page title="Семья и доступ" {actions} panel={edit ? panel : null} panelTitle={title} onclosepanel={() => (edit = null)}>
  <div class="m-section"><div class="z-label">Дети</div><div class="z-list">{#each kids as u (u.id)}{@render person(u)}{/each}</div>
    {#if isParent()}<button class="z-btn z-btn--ghost" style="align-self:flex-start" onclick={() => open('child')}><Icon name="plus" />Добавить ребёнка</button>{/if}
  </div>
  <div class="m-section"><div class="z-label">Взрослые</div><div class="z-list">{#each adults as u (u.id)}{@render person(u)}{/each}</div></div>
  {#if invites.length}
    <div class="m-section"><div class="z-label">Ждут ответа</div><div class="z-list">
      {#each invites as inv (inv.id)}
        <div class="z-row">
          <span class="avatar-md" style="background:var(--surface-sunken);color:var(--ink-muted)"><Icon name="mail" /></span>
          <div class="z-row__main"><span class="z-row__title">{inv.email}</span><span class="z-caption">{ROLES[inv.role][0].toUpperCase() + ROLES[inv.role].slice(1)} · отправлено {dayMonth(localISO(inv.sent_at || inv.created_at))}, истекает {dayMonth(localISO(inv.expires_at))}</span></div>
          <div class="z-row__end"><button class="z-btn z-btn--ghost" style="min-height:36px;padding:0 8px" onclick={() => resend(inv)}>Ещё раз</button><button class="z-iconbtn" aria-label="Отозвать" onclick={() => revoke(inv)}><Icon name="x" size={18} /></button></div>
        </div>
      {/each}
    </div></div>
  {/if}
</Page>
