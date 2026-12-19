<script>
  // Метка предмета (DS SubjectMark): цветная плитка с иконкой или 1–2 буквами.
  // id — предмет из справочника; color/icon/name переопределяют его (превью в редакторе).
  import { app, subjectMark, subjectLetters } from '../lib/state.svelte.js'
  import { ICON_PATH } from '../lib/subjects.js'

  let { id = null, size = '', color = null, icon = null, name = null, style = '' } = $props()
  const s = $derived(id != null ? (app.catalog?.subjects || []).find((x) => x.id === id) : null)
  const c = $derived(color ?? s?.color ?? 'slate')
  const ic = $derived(icon ?? s?.icon ?? 'letters')
  const label = $derived(name ?? s?.name ?? '')
  const letters = $derived(name != null ? subjectLetters(name, id) : subjectMark(id))
  const path = $derived(ICON_PATH[ic])
</script>

<span class="z-subject__mark z-subj--{c} {size ? 'z-subject__mark--' + size : ''}" role="img" aria-label={label} {style}>{#if path}<svg class="z-icon" viewBox="0 0 24 24" aria-hidden="true">{@html path}</svg>{:else}{letters}{/if}</span>
