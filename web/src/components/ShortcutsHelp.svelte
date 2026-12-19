<script>
  // Справка по клавишам (десктоп): открывается кнопкой «?» внизу бокового меню или клавишей «?».
  import Icon from './Icon.svelte'
  import Kbd from './Kbd.svelte'
  import { isParent } from '../lib/state.svelte.js'
  let { onclose } = $props()

  const parent = isParent()
  // Строка клавиш: токены через пробел; «+», «/», «–», «или» — разделители, остальное — клавиши.
  // Клавиша «+» пишется как «k:+».
  const SEP = new Set(['+', '/', '–', 'или'])
  const groups = [
    {
      title: 'Везде',
      rows: [
        parent && { keys: 'N', text: 'Новая оценка' },
        { keys: 'Л', text: 'Лента' },
        parent && { keys: 'В', text: 'Ввод за неделю' },
        { keys: 'А', text: 'Аналитика' },
        { keys: 'Ctrl + ↑ / ↓', text: 'Другой ребёнок' },
        { keys: 'Ctrl + ← / →', text: 'Другой учебный год' },
        { keys: '?', text: 'Эта справка' },
        { keys: 'Esc', text: 'Закрыть панель или окно' },
      ],
    },
    parent && {
      title: 'Новая оценка и выплата',
      rows: [
        { keys: '1 – 5', text: 'Выбрать оценку' },
        { keys: 'З или k:+', text: 'Зачёт' },
        { keys: 'Н или k:−', text: 'Не зачёт' },
        { keys: 'Enter', text: 'Сохранить' },
      ],
    },
    parent && {
      title: 'Ввод за неделю',
      rows: [
        { keys: '← → ↑ ↓', text: 'Перейти по клеткам' },
        { keys: '1 – 5', text: 'Поставить оценку за текущую работу' },
        { keys: 'Shift + 1–5', text: 'Поставить с выбором типа работы' },
        { keys: 'З или k:+', text: 'Поставить зачёт' },
        { keys: 'Н или k:−', text: 'Поставить не зачёт' },
        { keys: 'Enter', text: 'Подтвердить тип работы' },
        { keys: 'Backspace', text: 'Убрать последнюю оценку в клетке' },
        { keys: 'PgUp / PgDn', text: 'Соседняя неделя' },
      ],
    },
  ]
    .filter(Boolean)
    .map((g) => ({ ...g, rows: g.rows.filter(Boolean) }))

  // Пока окно открыто, остальные клавиши приложения не срабатывают (Tab работает как обычно).
  function key(e) {
    e.stopImmediatePropagation()
    if (e.key === 'Escape' || e.key === '?') { e.preventDefault(); onclose() }
  }
</script>

<svelte:window onkeydowncapture={key} />
<div class="dialog-scrim" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="z-dialog" role="dialog" aria-modal="true" aria-labelledby="kbd-help-title">
    <div class="z-sheet__head">
      <h2 class="z-title" id="kbd-help-title">Клавиши</h2>
      <button class="z-iconbtn" aria-label="Закрыть" onclick={onclose}><Icon name="x" /></button>
    </div>
    <div class="kbd-groups">
      {#each groups as g (g.title)}
        <section class="kbd-group">
          <div class="z-label">{g.title}</div>
          {#each g.rows as r (r.text)}
            <div class="kbd-row">
              <span class="kbd-keys">
                {#each r.keys.split(' ') as t, i (i)}{#if SEP.has(t)}<span class="kbd-sep">{t}</span>{:else}<Kbd>{t.startsWith('k:') ? t.slice(2) : t}</Kbd>{/if}{/each}
              </span>
              <span>{r.text}</span>
            </div>
          {/each}
        </section>
      {/each}
    </div>
  </div>
</div>
