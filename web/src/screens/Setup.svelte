<script>
  // Мастер первого запуска: администратор → валюта → дети → предметы.
  import { autoLook } from '../lib/subjects.js'
  import Icon from '../components/Icon.svelte'
  import PasswordPair from '../components/PasswordPair.svelte'
  import { api } from '../lib/api.js'
  import { app, signedIn, navigate } from '../lib/state.svelte.js'
  import { longDate } from '../lib/format.js'

  let step = $state(0)
  let admin = $state({ name: '', email: '', password: '' })
  let currency = $state('⭐')
  let customCur = $state('')
  let kids = $state([{ name: '', login: '', pin: '' }])
  const PRESET = ['Математика', 'Русский язык', 'Литературное чтение', 'Английский язык', 'Окружающий мир', 'ИЗО', 'Музыка', 'Физкультура', 'Технология', 'История', 'Биология', 'География', 'Физика', 'Химия', 'Информатика', 'Литература', 'Алгебра', 'Геометрия']
  let picked = $state(['Математика', 'Русский язык', 'Литературное чтение', 'Английский язык', 'Окружающий мир'])
  let extra = $state('')
  let pwOk = $state(false)
  let error = $state('')
  let busy = $state(false)
  const STEPS = ['Вы', 'Валюта', 'Дети', 'Предметы']

  const valid = $derived([
    admin.name.trim() && /.+@.+/.test(admin.email) && pwOk,
    (currency !== 'custom' || customCur.trim()) ,
    kids.every((k) => !k.name.trim() || (k.login.trim() && /^\d{4,8}$/.test(k.pin))),
    picked.length > 0,
  ])

  function toggle(s) { picked = picked.includes(s) ? picked.filter((x) => x !== s) : [...picked, s] }
  function addExtra() { const s = extra.trim(); if (s && !picked.includes(s)) picked = [...picked, s]; extra = '' }

  async function finish() {
    busy = true
    error = ''
    try {
      const me = await api('POST', '/api/setup', {
        admin: { name: admin.name.trim(), email: admin.email.trim(), password: admin.password },
        currency: currency === 'custom' ? customCur.trim() : currency,
        currency_position: 'after',
        children: kids.filter((k) => k.name.trim()).map((k) => ({ name: k.name.trim(), login: k.login.trim(), pin: k.pin })),
        subjects: picked.map((name, i) => ({ name, weight: 1, sort_order: i, ...autoLook(name) })),
      })
      app.needsSetup = false
      await signedIn(me)
      navigate('/', true)
    } catch (e) {
      error = e.message
    } finally {
      busy = false
    }
  }
</script>

<div class="auth">
  <div style="display:flex;flex-direction:column;gap:8px">
    <span class="z-label">Первый запуск · шаг {step + 1} из 4</span>
    <h1>{['Добро пожаловать', 'В чём считаем награды', 'Дети', 'Предметы'][step]}</h1>
    <div class="z-seg" role="list" aria-label="Шаги">{#each STEPS as s, i}<button role="listitem" aria-pressed={i === step} onclick={() => i < step && (step = i)}>{s}</button>{/each}</div>
  </div>

  {#if step === 0}
    <p class="body" style="color:var(--ink-muted)">Вы станете администратором: сможете приглашать родных, менять шкалу и делать резервные копии.</p>
    <div class="z-card" style="display:flex;flex-direction:column;gap:16px">
      <div class="z-field"><label for="an">Как вас называть</label><input class="z-input" id="an" bind:value={admin.name} placeholder="Например: Павел" /></div>
      <div class="z-field"><label for="ae">Email</label><input class="z-input" id="ae" type="email" autocomplete="username" bind:value={admin.email} /></div>
      <PasswordPair id="ap" label="Пароль" bind:password={admin.password} bind:ok={pwOk} />
    </div>
  {:else if step === 1}
    <p class="body" style="color:var(--ink-muted)">Валюта видна рядом со всеми суммами. Её можно поменять позже в настройках.</p>
    <div class="z-chips">
      {#each ['⭐', '₽', 'баллы', '🪙'] as c}<button class="z-chip" aria-pressed={currency === c} onclick={() => (currency = c)}>{c}</button>{/each}
      <button class="z-chip" aria-pressed={currency === 'custom'} onclick={() => (currency = 'custom')}>Своя</button>
    </div>
    {#if currency === 'custom'}<div class="z-field"><label for="cc">Своя валюта</label><input class="z-input" id="cc" bind:value={customCur} maxlength="16" /></div>{/if}
    <div class="z-notice z-notice--info"><Icon name="info" /><span>Шкала по умолчанию: 5 → +100, 4 → +50, 3 → −50, 2 → −100, 1 → −200, штраф ×1,5. Учебный год {app.suggestedYear ? longDate(app.suggestedYear.start_date) + ' – ' + longDate(app.suggestedYear.end_date) : ''} создастся сам.</span></div>
  {:else if step === 2}
    <p class="body" style="color:var(--ink-muted)">Дети входят по логину и PIN из 4–8 цифр. Почту для старших можно добавить позже.</p>
    {#each kids as k, i}
      <div class="z-card" style="display:flex;flex-direction:column;gap:12px">
        <div class="z-field"><label for="kn{i}">Имя</label><input class="z-input" id="kn{i}" bind:value={k.name} oninput={() => { if (!k.loginTouched) k.login = '' }} /></div>
        <div class="form-grid2">
          <div class="z-field"><label for="kl{i}">Логин</label><input class="z-input" id="kl{i}" autocapitalize="none" bind:value={k.login} oninput={() => (k.loginTouched = true)} /></div>
          <div class="z-field"><label for="kp{i}">PIN</label><input class="z-input z-num" id="kp{i}" inputmode="numeric" maxlength="8" bind:value={k.pin} /></div>
        </div>
      </div>
    {/each}
    <button class="z-btn z-btn--ghost" style="align-self:flex-start" onclick={() => kids.push({ name: '', login: '', pin: '' })}><Icon name="plus" />Ещё ребёнок</button>
  {:else}
    <p class="body" style="color:var(--ink-muted)">Отметьте предметы. Веса и порядок поменяете в справочнике.</p>
    <div class="z-chips">{#each [...new Set([...PRESET, ...picked])] as s}<button class="z-chip" aria-pressed={picked.includes(s)} onclick={() => toggle(s)}>{s}</button>{/each}</div>
    <div style="display:flex;gap:8px"><input class="z-input" placeholder="Другой предмет" bind:value={extra} onkeydown={(e) => e.key === 'Enter' && addExtra()} /><button class="z-btn z-btn--secondary" onclick={addExtra}>Добавить</button></div>
  {/if}

  {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
  <div style="flex:1"></div>
  <div class="btn-row">
    <button class="z-btn z-btn--secondary" disabled={step === 0} onclick={() => step--}>Назад</button>
    {#if step < 3}<button class="z-btn z-btn--primary" disabled={!valid[step]} onclick={() => step++}>Дальше</button>
    {:else}<button class="z-btn z-btn--primary" disabled={!valid[3] || busy} onclick={finish}>Готово</button>{/if}
  </div>
</div>
