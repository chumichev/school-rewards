<script>
  import Icon from '../components/Icon.svelte'
  import GradeChip from '../components/GradeChip.svelte'
  import MobileShell from '../components/MobileShell.svelte'
  import Feed from './Feed.svelte'
  import { app, link, isParent, isAdmin, year, money } from '../lib/state.svelte.js'
  import { get } from '../lib/api.js'
  import { yearShort, dayMonth, short, dec, plural } from '../lib/format.js'
  import { ROLES } from '../lib/labels.js'

  let backups = $state(null)
  let invites = $state([])
  $effect(() => {
    if (isAdmin()) {
      get('/api/backups').then((b) => (backups = b)).catch(() => {})
      get('/api/invites').then((i) => (invites = i.filter((x) => x.status === 'pending'))).catch(() => {})
    }
  })
  const y = $derived(year())
  const subs = $derived(app.catalog.subjects.filter((s) => !s.archived).length)
  const wts = $derived(app.catalog.work_types.filter((s) => !s.archived).length)
  const adults = $derived(app.users.filter((u) => u.role !== 'child').length)
  const WD = ['Воскресенье', 'Понедельник', 'Вторник', 'Среда', 'Четверг', 'Пятница', 'Суббота']
  const lastBackup = $derived(Array.isArray(backups) ? backups[0] : backups?.runs?.[0])
  const themeName = { system: 'тема как в системе', light: 'светлая тема', dark: 'тёмная тема' }
</script>

{#snippet row(href, icon, title, caption)}
  <a class="z-row" {href} use:link><GradeChip {icon} /><div class="z-row__main"><span class="z-row__title">{title}</span>{#if caption}<span class="z-caption">{caption}</span>{/if}</div><div class="z-row__end"><Icon name="chevron-right" size={18} /></div></a>
{/snippet}

{#if app.desktop}
  <Feed />
{:else}
  <MobileShell title="Ещё" gap>
    <div class="z-list"><a class="z-row" href="/settings" use:link><span class="avatar-md" style="background:var(--brand-soft);color:var(--brand-strong)">{app.me.name[0]}</span><div class="z-row__main"><span class="z-row__title">{app.me.name}</span><span class="z-caption">{ROLES[app.me.role][0].toUpperCase() + ROLES[app.me.role].slice(1)}{app.me.email ? ' · ' + app.me.email : ''}</span></div><div class="z-row__end"><Icon name="chevron-right" size={18} /></div></a></div>
    {#if isParent()}
      <div class="m-section"><div class="z-label">Справочники</div><div class="z-list">
        {@render row('/catalogs?tab=subjects', 'list', 'Предметы', `${subs} ${plural(subs, 'предмет', 'предмета', 'предметов')} · веса`)}
        {@render row('/catalogs?tab=work-types', 'layers', 'Типы работ', `${wts} ${plural(wts, 'тип', 'типа', 'типов')} · коэффициенты`)}
        {@render row('/catalogs?tab=scale', 'scale', 'Шкала вознаграждений', '5: +' + app.catalog.scale.amount_5 + ' · штраф ×' + short(app.catalog.scale.penalty_multiplier))}
      </div></div>
      <div class="m-section"><div class="z-label">Учебный процесс</div><div class="z-list">
        {@render row('/years', 'calendar', 'Учебные годы', y ? `${yearShort(y.name)}: ${dayMonth(y.start_date)} – ${dayMonth(y.end_date)} · ${y.periods.length} ${plural(y.periods.length, 'четверть', 'четверти', 'четвертей')}` : 'Не задан')}
        {@render row('/family', 'users', 'Семья и доступ', `${app.children.length} ${plural(app.children.length, 'ребёнок', 'ребёнка', 'детей')}, ${adults} ${plural(adults, 'взрослый', 'взрослых', 'взрослых')}${invites.length ? ' · ' + invites.length + ' ' + plural(invites.length, 'приглашение ждёт', 'приглашения ждут', 'приглашений ждут') : ''}`)}
        {@render row('/settings#digest', 'bell', 'Сводка для ребёнка', `${WD[app.settings.digest_weekday]} ${app.settings.digest_time} · порог ${dec(app.settings.low_average)} · просадка ${dec(app.settings.drop_threshold)}`)}
      </div></div>
    {/if}
    <div class="m-section"><div class="z-label">Система</div><div class="z-list">
      {#if isAdmin()}{@render row('/backups', 'shield', 'Резервные копии', lastBackup ? 'Последняя ' + dayMonth(lastBackup.started_at || lastBackup.at || lastBackup.created_at || '') : 'Настроить расписание и место хранения')}{/if}
      {@render row('/settings', 'palette', 'Валюта и оформление', `${app.settings.currency} · ${themeName[app.theme] || themeName.system}`)}
      {#if isParent()}{@render row('/audit', 'history', 'Журнал изменений', 'Все правки оценок и выплат')}{/if}
    </div></div>
  </MobileShell>
{/if}
