<script>
  import { app, ui, route, boot, applyTheme, isChild, navigate } from './lib/state.svelte.js'
  import Toast from './components/Toast.svelte'
  import Sheet from './components/Sheet.svelte'
  import ContextPicker from './components/ContextPicker.svelte'
  import GradeForm from './components/GradeForm.svelte'
  import EntryCard from './components/EntryCard.svelte'
  import PayoutCard from './components/PayoutCard.svelte'
  import PayoutForm from './components/PayoutForm.svelte'
  import Login from './screens/Login.svelte'
  import Setup from './screens/Setup.svelte'
  import InviteAccept from './screens/InviteAccept.svelte'
  import ResetPassword from './screens/ResetPassword.svelte'
  import Feed from './screens/Feed.svelte'
  import Payouts from './screens/Payouts.svelte'
  import Analytics from './screens/Analytics.svelte'
  import Week from './screens/Week.svelte'
  import More from './screens/More.svelte'
  import Catalogs from './screens/Catalogs.svelte'
  import Years from './screens/Years.svelte'
  import Family from './screens/Family.svelte'
  import Backups from './screens/Backups.svelte'
  import Settings from './screens/Settings.svelte'
  import Audit from './screens/Audit.svelte'
  import KidHome from './screens/KidHome.svelte'
  import KidSubject from './screens/KidSubject.svelte'
  import KidWeekly from './screens/KidWeekly.svelte'

  applyTheme()
  boot()

  const p = $derived(route.path)
  const parentRoutes = { '/': Feed, '/payouts': Payouts, '/analytics': Analytics, '/week': Week, '/more': More, '/catalogs': Catalogs, '/years': Years, '/family': Family, '/backups': Backups, '/settings': Settings, '/audit': Audit }

  $effect(() => {
    if (!app.ready || app.needsSetup) return
    const pub = p === '/login' || p.startsWith('/invite/') || p.startsWith('/reset/')
    if (!app.me && !pub) navigate('/login', true)
    else if (app.me && p === '/login') navigate('/', true)
  })

  let sheetEditing = $state(false)
  $effect(() => { void ui.sheet; sheetEditing = false })
  const closeSheet = () => (ui.sheet = null)
</script>

{#if !app.ready}
  <div></div>
{:else if app.needsSetup}
  <Setup />
{:else if p.startsWith('/invite/')}
  <InviteAccept token={p.slice(8)} />
{:else if p.startsWith('/reset/')}
  <ResetPassword token={p.slice(7)} />
{:else if !app.me}
  <Login />
{:else if isChild()}
  {#if p.startsWith('/subject/')}<KidSubject id={+p.slice(9)} />
  {:else if p === '/weekly'}<KidWeekly />
  {:else if p === '/settings'}<Settings />
  {:else}<KidHome />{/if}
{:else}
  {@const Screen = parentRoutes[p] || Feed}
  <Screen />
  {#if ui.contextOpen}<ContextPicker />{/if}
  {#if ui.sheet && !app.desktop}
    {#if ui.sheet.kind === 'grade-new'}
      <Sheet title="Новая оценка" onclose={closeSheet} gap={14}><GradeForm childId={app.childId} preset={ui.sheet.preset || {}} onsaved={closeSheet} /></Sheet>
    {:else if ui.sheet.kind === 'grade'}
      <Sheet title={sheetEditing ? 'Правка оценки' : ui.sheet.title || 'Оценка'} onclose={closeSheet}><EntryCard id={ui.sheet.id} onclose={closeSheet} bind:editing={sheetEditing} /></Sheet>
    {:else if ui.sheet.kind === 'payout'}
      <Sheet title={sheetEditing ? 'Правка выплаты' : 'Выплата'} onclose={closeSheet}><PayoutCard payout={ui.sheet.payout} onclose={closeSheet} bind:editing={sheetEditing} /></Sheet>
    {:else if ui.sheet.kind === 'payout-new'}
      <Sheet title="Выплата" onclose={closeSheet}><PayoutForm childId={app.childId} onsaved={closeSheet} /></Sheet>
    {/if}
  {/if}
{/if}
<Toast />
