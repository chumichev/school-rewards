<script>
  // Настройки: профиль, уведомления, оформление; для родителей — валюта и сводка; для админа — почта.
  import Icon from '../components/Icon.svelte'
  import PasswordPair from '../components/PasswordPair.svelte'
  import Page from '../components/Page.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import { app, toast, setTheme, isParent, isAdmin, isChild, navigate, reloadCore } from '../lib/state.svelte.js'
  import { get, post, put, patch, api } from '../lib/api.js'
  import { dec, parseCoef, short } from '../lib/format.js'
  import { pushSupported, pushState, subscribe, unsubscribe } from '../lib/push.js'

  let name = $state(app.me.name)
  let notify = $state({ notify_push: app.me.notify_push, notify_email: app.me.notify_email, notify_digest: app.me.notify_digest })
  let pw = $state({ current: '', next: '' })
  let pwOk = $state(false)
  let g = $state({ ...app.settings, low_average: short(app.settings.low_average), drop_threshold: short(app.settings.drop_threshold) })
  let smtp = $state(null)
  let smtpPass = $state('')
  let push = $state({ supported: false })
  let err = $state({})

  $effect(() => {
    if (isAdmin()) get('/api/settings/smtp').then((s) => (smtp = { ...s, port: s.port || 587, security: s.security || 'starttls' }))
    pushState().then((p) => (push = p)).catch(() => {})
  })
  $effect(() => { if (location.hash === '#digest') setTimeout(() => document.getElementById('digest')?.scrollIntoView(), 50) })

  async function run(key, fn, ok) {
    err[key] = ''
    try { await fn(); if (ok) toast(ok) } catch (e) { err[key] = e.message }
  }
  const saveProfile = () => run('profile', async () => { const r = await patch('/api/auth/me', { name: name.trim(), ...notify }); app.me = r.user ?? r ?? app.me; await reloadCore() }, 'Сохранено')
  const savePw = () => run('pw', async () => { await patch('/api/auth/me', { current_password: pw.current, new_password: pw.next }); pw = { current: '', next: '' } }, 'Пароль изменён')
  const saveGeneral = () => run('general', async () => {
    await patch('/api/settings', { currency: g.currency, currency_position: g.currency_position, digest_weekday: +g.digest_weekday, digest_time: g.digest_time, low_average: parseCoef(g.low_average), drop_threshold: parseCoef(g.drop_threshold) })
    await reloadCore()
  }, 'Сохранено')
  const saveSmtp = () => run('smtp', async () => { const { password_set, ...cfg } = smtp; await put('/api/settings/smtp', { ...cfg, port: +smtp.port, password: smtpPass || undefined }); smtpPass = '' }, 'Почта сохранена')
  const testSmtp = () => run('smtp', () => post('/api/settings/smtp/test'), 'Тестовое письмо отправлено')
  const togglePush = () => run('push', async () => { if (push.subscribed) await unsubscribe(); else await subscribe(); push = await pushState() }, null)
  const testPush = () => run('push', () => post('/api/push/test'), 'Уведомление отправлено')
  async function logout() { try { await api('POST', '/api/auth/logout', {}) } catch {} app.me = null; navigate('/login', true) }

  const WDS = ['Вс', 'Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб']
  const chipH = $derived(app.desktop ? 'min-height:36px' : '')
</script>

{#snippet errorOf(k)}{#if err[k]}<div class="z-notice z-notice--error"><span>{err[k]}</span></div>{/if}{/snippet}

{#snippet body()}
  <div style={app.desktop ? 'display:grid;grid-template-columns:repeat(auto-fill,minmax(420px,1fr));gap:16px;align-items:start' : 'display:flex;flex-direction:column;gap:20px'}>
    <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
      <span class="z-heading">Профиль</span>
      <div class="z-field"><label for="st-nm">Имя</label><input class="z-input" id="st-nm" bind:value={name} /></div>
      <div class="m-section"><div class="z-label">Уведомления</div>
        <label class="z-row" style="padding:0;min-height:44px;background:transparent"><input type="checkbox" bind:checked={notify.notify_digest} style="width:20px;height:20px" /><span class="z-row__main"><span class="z-row__title">{isChild() ? 'Итоги недели' : 'Еженедельная сводка'}</span><span class="z-caption">Что подтянуть и чем можно гордиться</span></span></label>
        <label class="z-row" style="padding:0;min-height:44px;background:transparent"><input type="checkbox" bind:checked={notify.notify_push} style="width:20px;height:20px" /><span class="z-row__main"><span class="z-row__title">Push на устройства</span></span></label>
        <label class="z-row" style="padding:0;min-height:44px;background:transparent"><input type="checkbox" bind:checked={notify.notify_email} disabled={!app.me.email} style="width:20px;height:20px" /><span class="z-row__main"><span class="z-row__title">Письмом</span>{#if !app.me.email}<span class="z-caption">Нужен email в профиле</span>{/if}</span></label>
      </div>
      {@render errorOf('profile')}
      <button class="z-btn z-btn--primary" onclick={saveProfile}>Сохранить</button>
    </div>

    <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
      <span class="z-heading">Это устройство</span>
      <div class="m-section"><div class="z-label">Тема</div>
        <div class="z-seg" role="group" aria-label="Тема"><button aria-pressed={app.theme === 'system'} onclick={() => setTheme('system')}>Как в системе</button><button aria-pressed={app.theme === 'light'} onclick={() => setTheme('light')}>Светлая</button><button aria-pressed={app.theme === 'dark'} onclick={() => setTheme('dark')}>Тёмная</button></div>
      </div>
      <div class="m-section"><div class="z-label">Push-уведомления</div>
        {#if !push.supported}<p class="z-caption" style="margin:0">{pushSupported() ? '' : 'Нужен HTTPS-адрес и браузер с поддержкой push. На iPhone — добавьте «Школьный дневник» на экран «Домой».'}</p>
        {:else}<div class="btn-row"><button class="z-btn z-btn--secondary" onclick={togglePush}>{push.subscribed ? 'Отключить здесь' : 'Включить здесь'}</button><button class="z-btn z-btn--ghost" disabled={!push.subscribed} onclick={testPush}>Проверить</button></div>{/if}
        {@render errorOf('push')}
      </div>
      <button class="z-btn z-btn--ghost" style="align-self:flex-start" onclick={logout}><Icon name="log-out" />Выйти</button>
    </div>

    {#if app.me.has_password}
      <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
        <span class="z-heading">Пароль</span>
        <div class="z-field"><label for="st-cp">Текущий пароль</label><input class="z-input" id="st-cp" type="password" autocomplete="current-password" bind:value={pw.current} /></div>
        <PasswordPair id="st-np" label="Новый пароль" bind:password={pw.next} bind:ok={pwOk} />
        {@render errorOf('pw')}
        <button class="z-btn z-btn--secondary" disabled={!pw.current || !pwOk} onclick={savePw}>Сменить пароль</button>
      </div>
    {/if}

    {#if isParent()}
      <div class="z-card" id="digest" style="display:flex;flex-direction:column;gap:16px">
        <span class="z-heading">Валюта и сводка</span>
        <div class="form-grid2">
          <div class="z-field"><label for="st-cur">Валюта</label><input class="z-input" id="st-cur" bind:value={g.currency} maxlength="16" /></div>
          <div class="m-section"><div class="z-label">Где писать</div><div class="z-chips"><button class="z-chip" style={chipH} aria-pressed={g.currency_position === 'after'} onclick={() => (g.currency_position = 'after')}>100 {g.currency}</button><button class="z-chip" style={chipH} aria-pressed={g.currency_position === 'before'} onclick={() => (g.currency_position = 'before')}>{g.currency} 100</button></div></div>
        </div>
        <div class="m-section"><div class="z-label">День сводки</div><div class="z-chips">{#each WDS as d, i}<button class="z-chip" style={chipH} aria-pressed={+g.digest_weekday === i} onclick={() => (g.digest_weekday = i)}>{d}</button>{/each}</div></div>
        <div class="form-grid2">
          <div class="z-field"><label for="st-dt">Время</label><input class="z-input" id="st-dt" type="time" bind:value={g.digest_time} /></div>
          <div class="z-field"><label for="st-low">Порог среднего</label><input class="z-input z-num" id="st-low" inputmode="decimal" bind:value={g.low_average} /></div>
        </div>
        <div class="z-field"><label for="st-drop">Просадка за 2 недели</label><input class="z-input z-num" id="st-drop" inputmode="decimal" bind:value={g.drop_threshold} /><p class="z-caption">Предмет попадёт в «Давай подтянем», если средний за 2 недели ниже прошлых двух на это значение или ниже порога.</p></div>
        {@render errorOf('general')}
        <button class="z-btn z-btn--primary" onclick={saveGeneral}>Сохранить</button>
      </div>
    {/if}

    {#if isAdmin() && smtp}
      <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
        <span class="z-heading">Почта для приглашений</span>
        <div class="form-grid2">
          <div class="z-field"><label for="sm-h">SMTP-сервер</label><input class="z-input" id="sm-h" bind:value={smtp.host} placeholder="smtp.yandex.ru" /></div>
          <div class="z-field"><label for="sm-p">Порт</label><input class="z-input z-num" id="sm-p" inputmode="numeric" bind:value={smtp.port} /></div>
        </div>
        <div class="m-section"><div class="z-label">Защита</div><div class="z-chips">{#each [['starttls', 'STARTTLS'], ['tls', 'TLS'], ['none', 'Нет']] as [k, n]}<button class="z-chip" style={chipH} aria-pressed={smtp.security === k} onclick={() => (smtp.security = k)}>{n}</button>{/each}</div></div>
        <div class="form-grid2">
          <div class="z-field"><label for="sm-u">Логин</label><input class="z-input" id="sm-u" bind:value={smtp.username} /></div>
          <div class="z-field"><label for="sm-pw">Пароль приложения</label><input class="z-input" id="sm-pw" type="password" bind:value={smtpPass} placeholder={smtp.password_set ? 'сохранён' : ''} /></div>
        </div>
        <div class="z-field"><label for="sm-f">Отправитель</label><input class="z-input" id="sm-f" bind:value={smtp.from} placeholder="Школьный дневник <family@example.com>" /></div>
        {@render errorOf('smtp')}
        <div class="btn-row"><button class="z-btn z-btn--primary" onclick={saveSmtp}>Сохранить</button><button class="z-btn z-btn--secondary" onclick={testSmtp}>Тестовое письмо</button></div>
      </div>
    {/if}
  </div>
{/snippet}

{#if isChild() && !app.desktop}
  <MobileShell title="Настройки" back="/" tabs={false}>{@render body()}</MobileShell>
{:else if isChild()}
  <div class="auth" style="max-width:none;padding:24px 32px">{@render body()}</div>
{:else}
  <Page title="Настройки">{@render body()}</Page>
{/if}
