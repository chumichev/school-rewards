<script>
  // Резервные копии (админ): статус, расписание, места хранения, ключ, восстановление.
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import Page from '../components/Page.svelte'
  import { app, toast } from '../lib/state.svelte.js'
  import { get, put, post, api } from '../lib/api.js'
  import { bytes, dayMonth, longDate, localISO, time, weekday } from '../lib/format.js'

  let s = $state(null)
  let runs = $state([])
  let archives = $state([])
  let edit = $state(null) // 'targets' | 'schedule' | 'key' | { restore: name } | 'upload'
  let f = $state({})
  let error = $state('')
  let busy = $state(false)
  const WD = ['воскресенье', 'понедельник', 'вторник', 'среда', 'четверг', 'пятница', 'суббота']
  const WDS = ['Вс', 'Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб']
  const TYPES = { local: 'Папка на сервере', s3: 'S3', webdav: 'WebDAV' }

  async function load() {
    s = await get('/api/backups/settings')
    runs = await get('/api/backups')
    if (s.targets.length) get('/api/backups/targets/0/archives').then((a) => (archives = [...a].sort().reverse())).catch(() => (archives = []))
  }
  $effect(() => { load() })

  const last = $derived(runs[0] || s?.last)
  const ok = $derived(last && last.status === 'ok')
  const runOf = (name) => runs.find((r) => r.filename === name)
  const dateOf = (name) => { const m = /(\d{4})(\d{2})(\d{2})-/.exec(name); return m ? `${m[1]}-${m[2]}-${m[3]}` : null }

  function open(kind, extra) {
    error = ''
    edit = extra ? { [kind]: extra } : kind
    if (kind === 'schedule') f = { enabled: s.enabled, weekday: s.weekday, time: s.time, keep: s.keep }
    else if (kind === 'key') f = { passphrase: '' }
    else if (kind === 'targets') f = { targets: s.targets.map((t) => ({ ...t, secret: null })) }
    else f = { passphrase: '', file: null }
  }
  function body(extra) {
    return { enabled: s.enabled, weekday: s.weekday, time: s.time, keep: s.keep, targets: s.targets.map((t) => { const { secret_set, ...c } = t; return { ...c, secret: null } }), ...extra }
  }
  async function saveSettings() {
    busy = true; error = ''
    try {
      if (edit === 'schedule') await put('/api/backups/settings', body({ enabled: f.enabled, weekday: +f.weekday, time: f.time, keep: +f.keep }))
      else if (edit === 'key') await put('/api/backups/settings', body({ passphrase: f.passphrase }))
      else if (edit === 'targets') await put('/api/backups/settings', body({ targets: f.targets.map((t) => { const { secret_set, ...c } = t; return c }) }))
      toast('Сохранено'); edit = null; await load()
    } catch (e) { error = e.message } finally { busy = false }
  }
  async function now() {
    busy = true
    try { await post('/api/backups'); toast('Копия сделана'); await load() } catch (e) { toast(e.message) } finally { busy = false }
  }
  async function restore() {
    busy = true; error = ''
    try {
      if (edit.restore) await post('/api/backups/restore', { target: 0, name: edit.restore, passphrase: f.passphrase })
      else { const fd = new FormData(); fd.append('file', f.file); fd.append('passphrase', f.passphrase); await api('POST', '/api/backups/restore', fd) }
      toast('Копия проверена. Приложение перезапускается…')
      setTimeout(() => location.reload(), 4000)
    } catch (e) { error = e.message } finally { busy = false }
  }
  const addTarget = (type) => f.targets.push(type === 'local' ? { type, name: 'Папка на сервере', path: '/data/backups' } : type === 's3' ? { type, name: 'S3', endpoint: '', region: '', bucket: '', prefix: '', access_key: '', secret: '' } : { type, name: 'WebDAV', url: '', username: '', secret: '' })
  const where = $derived(s?.targets.map((t) => (TYPES[t.type] || t.type) + (t.bucket ? ' · ' + t.bucket + (t.prefix ? '/' + t.prefix : '') : t.path ? ' · ' + t.path : t.url ? ' · ' + t.url : '')).join(', ') || 'Не выбрано')
  const title = $derived(!edit ? '' : edit === 'schedule' ? 'Расписание' : edit === 'key' ? 'Ключ шифрования' : edit === 'targets' ? 'Куда сохранять' : edit === 'upload' ? 'Восстановить из файла' : 'Восстановить копию')
</script>

{#snippet settingRow(kind, icon, title, caption)}
  <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" onclick={() => open(kind)}><GradeChip {icon} /><div class="z-row__main"><span class="z-row__title">{title}</span><span class="z-caption">{caption}</span></div><div class="z-row__end"><Icon name="chevron-right" size={18} /></div></button>
{/snippet}

{#snippet panel()}
  {#if edit === 'schedule'}
    <label class="z-row" style="padding:0;min-height:44px;background:transparent;cursor:pointer"><input type="checkbox" bind:checked={f.enabled} style="width:20px;height:20px" /><span class="z-row__title">Делать копии автоматически</span></label>
    <div class="m-section"><div class="z-label">День недели</div><div class="z-chips">{#each WDS as d, i}<button class="z-chip" style="min-height:36px" aria-pressed={+f.weekday === i} onclick={() => (f.weekday = i)}>{d}</button>{/each}</div></div>
    <div class="form-grid2">
      <div class="z-field"><label for="bk-t">Время</label><input class="z-input" id="bk-t" type="time" bind:value={f.time} /></div>
      <div class="z-field"><label for="bk-k">Хранить копий</label><input class="z-input z-num" id="bk-k" type="number" min="1" max="100" bind:value={f.keep} /></div>
    </div>
  {:else if edit === 'key'}
    <div class="z-notice z-notice--warn"><Icon name="lock" /><span>Без этого пароля восстановить копию нельзя. Запишите его в надёжное место — сервер его не покажет.</span></div>
    <div class="z-field"><label for="bk-p">{s.passphrase_set ? 'Новый пароль шифрования' : 'Пароль шифрования'}</label><input class="z-input" id="bk-p" type="password" autocomplete="new-password" bind:value={f.passphrase} /><p class="z-caption">Не короче 10 символов.</p></div>
  {:else if edit === 'targets'}
    {#each f.targets as t, i}
      <div class="z-card" style="display:flex;flex-direction:column;gap:12px;box-shadow:inset 0 0 0 1px var(--line)">
        <div style="display:flex;align-items:center;gap:8px"><span class="z-heading" style="flex:1">{TYPES[t.type]}</span><button class="z-iconbtn" aria-label="Убрать" onclick={() => f.targets.splice(i, 1)}><Icon name="x" size={18} /></button></div>
        {#if t.type === 'local'}<div class="z-field"><label for="tp{i}">Папка</label><input class="z-input" id="tp{i}" bind:value={t.path} /></div>
        {:else if t.type === 's3'}
          <div class="z-field"><label for="te{i}">Адрес</label><input class="z-input" id="te{i}" bind:value={t.endpoint} placeholder="s3.example.com" /></div>
          <div class="form-grid2"><div class="z-field"><label for="tb{i}">Бакет</label><input class="z-input" id="tb{i}" bind:value={t.bucket} /></div><div class="z-field"><label for="tx{i}">Папка</label><input class="z-input" id="tx{i}" bind:value={t.prefix} /></div></div>
          <div class="form-grid2"><div class="z-field"><label for="ta{i}">Ключ доступа</label><input class="z-input" id="ta{i}" bind:value={t.access_key} /></div><div class="z-field"><label for="ts{i}">Секрет</label><input class="z-input" id="ts{i}" type="password" placeholder={t.secret_set ? 'сохранён' : ''} oninput={(e) => (t.secret = e.target.value)} /></div></div>
        {:else}
          <div class="z-field"><label for="tu{i}">Адрес папки</label><input class="z-input" id="tu{i}" bind:value={t.url} placeholder="https://webdav.example.com/backups/" /></div>
          <div class="form-grid2"><div class="z-field"><label for="tn{i}">Логин</label><input class="z-input" id="tn{i}" bind:value={t.username} /></div><div class="z-field"><label for="tw{i}">Пароль</label><input class="z-input" id="tw{i}" type="password" placeholder={t.secret_set ? 'сохранён' : ''} oninput={(e) => (t.secret = e.target.value)} /></div></div>
        {/if}
      </div>
    {/each}
    <div class="z-chips">{#each Object.entries(TYPES) as [k, n]}<button class="z-chip" style="min-height:36px" onclick={() => addTarget(k)}><Icon name="plus" size={16} />{n}</button>{/each}</div>
  {:else}
    <div class="z-notice z-notice--warn"><Icon name="info" /><span>Текущие данные заменятся данными из копии, приложение перезапустится. Прежние данные останутся на сервере в папке before-restore.</span></div>
    {#if edit === 'upload'}<div class="z-field"><label for="bk-f">Файл копии</label><input class="z-input" id="bk-f" type="file" accept=".age" style="padding-top:10px" onchange={(e) => (f.file = e.target.files[0])} /></div>
    {:else}<p class="body" style="margin:0">{edit.restore}</p>{/if}
    <div class="z-field"><label for="bk-rp">Пароль шифрования копии</label><input class="z-input" id="bk-rp" type="password" bind:value={f.passphrase} /></div>
  {/if}
  {#if error}<div class="z-notice z-notice--error"><span>{error}</span></div>{/if}
  {#if edit === 'schedule' || edit === 'key' || edit === 'targets'}
    <button class="z-btn z-btn--primary z-btn--block" disabled={busy} onclick={saveSettings}>Сохранить</button>
  {:else}
    <button class="z-btn z-btn--danger z-btn--block" disabled={busy || !f.passphrase || (edit === 'upload' && !f.file)} onclick={restore}>Заменить данные и перезапустить</button>
  {/if}
{/snippet}

<Page title="Резервные копии" panel={edit ? panel : null} panelTitle={title} onclosepanel={() => (edit = null)}>
  {#if s}
    <div class="z-card" style="display:flex;gap:12px;align-items:flex-start">
      <span class="z-grade" style="background:var({!last ? '--surface-sunken' : ok ? '--plus-soft' : '--minus-soft'});color:var({!last ? '--ink' : ok ? '--plus' : '--minus'})"><Icon name={!last ? 'info' : ok ? 'check' : 'x'} /></span>
      <div style="flex:1;display:flex;flex-direction:column;gap:2px">
        <span class="z-heading">{!last ? 'Копий ещё не было' : ok ? 'Всё в порядке' : 'Последняя копия не удалась'}</span>
        <span class="z-caption">
          {#if last}Последняя — {weekday(localISO(last.started_at))}, {dayMonth(localISO(last.started_at))} в {time(last.started_at)}{last.size ? ', ' + bytes(last.size) : ''}, зашифрована.{/if}
          {#if last && !ok}{last.error || last.results?.filter((r) => !r.ok).map((r) => r.target + ': ' + r.error).join('; ')}{/if}
          {#if s.enabled && s.next_run} Следующая — {weekday(localISO(s.next_run))}, {dayMonth(localISO(s.next_run))}.{:else if !s.enabled} Автоматические копии выключены.{/if}
        </span>
      </div>
    </div>
    {#if !s.passphrase_set}<div class="z-notice z-notice--warn"><Icon name="key" /><span>Задайте пароль шифрования — без него копии не делаются.</span></div>{/if}
    <button class="z-btn z-btn--secondary z-btn--block" style={app.desktop ? 'align-self:flex-start;width:auto' : ''} disabled={busy || !s.passphrase_set} onclick={now}><Icon name="refresh" />Сделать копию сейчас</button>
    <div class="m-section"><div class="z-label">Настройки</div><div class="z-list">
      {@render settingRow('targets', 'cloud', 'Куда сохранять', where)}
      {@render settingRow('schedule', 'calendar', 'Расписание', s.enabled ? `Раз в неделю, ${WD[s.weekday]} ${s.time}` : 'Выключено')}
      {@render settingRow('schedule', 'history', 'Хранить', `Последние ${s.keep} копий`)}
      {@render settingRow('key', 'key', 'Ключ шифрования', s.passphrase_set ? 'Сохранён · сменить' : 'Не задан')}
    </div></div>
    <div class="m-section"><div class="z-label">Копии</div>
      {#if archives.length}
        <div class="z-list">
          {#each archives.slice(0, 20) as a (a)}
            {@const r = runOf(a)}
            <button class="z-row" style="width:100%;border:0;cursor:pointer;text-align:left" onclick={() => open('restore', a)}><GradeChip icon="history" /><div class="z-row__main"><span class="z-row__title">{dateOf(a) ? longDate(dateOf(a)) : a}</span><span class="z-caption">{r?.size ? bytes(r.size) + ' · ' : ''}{r ? (r.trigger === 'manual' ? 'вручную' : 'автоматически') : 'в хранилище'}</span></div><div class="z-row__end"><span class="z-caption" style="color:var(--brand)">Восстановить</span></div></button>
          {/each}
        </div>
      {:else}<div class="z-card empty">Копий в хранилище пока нет.</div>{/if}
      <button class="z-btn z-btn--ghost" style="align-self:flex-start" onclick={() => open('upload')}><Icon name="upload" />Восстановить из файла</button>
    </div>
  {/if}
</Page>
