<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type GameInfo, type PublicGame } from '../lib/api'
  import { router } from '../lib/router.svelte'
  import { myGames } from '../lib/session'
  import { startsAt } from '../lib/format'

  let code = $state('')
  let games = $state<PublicGame[] | null>(null)
  let gamesFailed = $state(false)
  let mine = $state<{ code: string; info: GameInfo }[]>([])
  let city = $state(loadCity())

  const cities = $derived([...new Set((games ?? []).map((g) => g.city).filter((c): c is string => !!c))].sort())
  const shown = $derived(
    (games ?? []).filter((g) => !city || !cities.includes(city) || !g.city || g.city === city),
  )
  // Мои игры не дублируем в анонсах.
  const shownOther = $derived(shown.filter((g) => !mine.some((m) => m.code === g.code)))

  function loadCity(): string {
    try {
      return localStorage.getItem('qa:city') ?? ''
    } catch {
      return ''
    }
  }

  function pickCity(c: string) {
    city = c
    try {
      localStorage.setItem('qa:city', c)
    } catch {
      /* без сохранения */
    }
  }

  function go(e: SubmitEvent) {
    e.preventDefault()
    const c = code.trim().toUpperCase()
    if (c) router.go(`/g/${encodeURIComponent(c)}`)
  }

  function open(c: string) {
    router.go(`/g/${encodeURIComponent(c)}`)
  }

  function statusLine(g: PublicGame): string {
    if (g.status === 'running') return 'Идёт сейчас'
    if (g.registration_open) {
      const n = g.max_teams ? `${g.teams} из ${g.max_teams}` : `${g.teams}`
      return g.solo ? `Запись открыта · участников: ${g.teams}` : `Запись открыта · команд: ${n}`
    }
    return 'Запись закрыта'
  }

  onMount(() => {
    api
      .games()
      .then((list) => (games = list))
      .catch(() => {
        games = []
        gamesFailed = true
      })
    // Последние пять игр с этого устройства; завершённые тоже — там результаты.
    const codes = myGames().slice(0, 5)
    Promise.all(
      codes.map((c) =>
        api
          .gameInfo(c)
          .then((info) => ({ code: c, info }))
          .catch(() => null),
      ),
    ).then((list) => (mine = list.filter((m) => m !== null)))
  })
</script>

<main class="page">
  <div class="hero">
    <img src="/icon.svg" alt="" width="64" height="64" />
    <h1>QuestAround</h1>
    <p class="muted">Городские квесты на велосипеде и пешком: командой по улицам, загадки, локации, кто быстрее.</p>
  </div>

  <form class="card stack" onsubmit={go}>
    <div>
      <label for="code">Есть код игры?</label>
      <div class="row">
        <input id="code" class="grow" bind:value={code} autocomplete="off" autocapitalize="characters" placeholder="Например, 6U9VKF" maxlength="12" />
        <button disabled={!code.trim()}>Войти</button>
      </div>
    </div>
  </form>

  {#if mine.length}
    <section>
      <h2>Мои игры</h2>
      <div class="stack">
        {#each mine as m (m.code)}
          <button class="game card" onclick={() => open(m.code)}>
            <span class="title">{m.info.title}</span>
            <span class="row wrap">
              {#if m.info.status === 'running'}<span class="badge warn">Идёт — продолжить</span>
              {:else if m.info.status === 'finished'}<span class="badge">Завершена — результаты</span>
              {:else}<span class="badge ok">Скоро старт</span>{/if}
              {#if m.info.starts_at && m.info.status === 'pending'}<span class="muted small">{startsAt(m.info.starts_at)}</span>{/if}
            </span>
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <section>
    <h2>Ближайшие игры</h2>
    {#if cities.length > 1}
      <div class="row wrap chips">
        <button class="chip" class:on={!city || !cities.includes(city)} onclick={() => pickCity('')}>Все города</button>
        {#each cities as c (c)}
          <button class="chip" class:on={city === c} onclick={() => pickCity(c)}>{c}</button>
        {/each}
      </div>
    {/if}

    {#if games === null}
      <div class="spinner"></div>
    {:else if gamesFailed}
      <p class="muted">Не удалось загрузить список игр — проверьте связь.</p>
    {:else if !shownOther.length}
      <p class="muted">
        {shown.length ? 'Других открытых игр пока нет.' : 'Сейчас анонсов нет.'} Следите за новостями организаторов — или введите код, если он у вас уже есть.
      </p>
    {:else}
      <div class="stack">
        {#each shownOther as g (g.code)}
          <button class="game card" onclick={() => open(g.code)}>
            <span class="title">{g.title}</span>
            {#if g.starts_at || g.city}
              <span class="when">🗓 {g.starts_at ? startsAt(g.starts_at) : 'Дата уточняется'}{g.city && cities.length > 1 ? ` · ${g.city}` : ''}</span>
            {/if}
            {#if g.note}<span class="note">{g.note}</span>{:else if g.description}<span class="note muted">{g.description}</span>{/if}
            <span class="row wrap">
              <span class="badge" class:ok={g.registration_open} class:warn={g.status === 'running'}>{statusLine(g)}</span>
            </span>
          </button>
        {/each}
      </div>
    {/if}
  </section>

  <section>
    <h2>Как это устроено</h2>
    <ol class="how card">
      <li><strong>Соберите команду.</strong> Капитан регистрирует её по ссылке на игру и рассылает друзьям приглашение.</li>
      <li><strong>Старт.</strong> В назначенное время открывается первое задание — загадка, место на карте или фото-задание.</li>
      <li><strong>Ищите и отвечайте.</strong> Добирайтесь до точек на велосипеде или пешком, вводите коды и ответы прямо в браузере. Застряли — берите подсказку.</li>
      <li><strong>Финиш.</strong> Побеждает команда с лучшим результатом с учётом штрафов и бонусов. Таблица результатов — после игры.</li>
    </ol>
    <p class="muted small">Приложение ставить не нужно: всё работает в браузере телефона. Можно добавить на главный экран.</p>
  </section>
</main>

<style>
  .hero {
    text-align: center;
    margin: 2rem 0 1.25rem;
  }
  .hero img {
    border-radius: 16px;
    margin-bottom: 0.5rem;
  }
  .hero p {
    max-width: 30rem;
    margin-inline: auto;
  }
  section {
    margin-top: 1.75rem;
  }
  h2 {
    font-size: 1.1rem;
    margin: 0 0 0.6rem;
  }
  input {
    text-transform: uppercase;
    letter-spacing: 0.1em;
    font-weight: 600;
  }
  .game {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.35rem;
    width: 100%;
    text-align: left;
    font: inherit;
    color: inherit;
    cursor: pointer;
    border: 1px solid var(--line);
  }
  .game:hover {
    border-color: var(--accent);
  }
  .title {
    font-weight: 700;
    font-size: 1.05rem;
  }
  .when {
    font-weight: 600;
    color: var(--accent);
  }
  .note {
    white-space: pre-line;
    font-size: 0.92rem;
    display: -webkit-box;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .chips {
    margin-bottom: 0.75rem;
    gap: 0.4rem;
  }
  .chip {
    border-radius: 999px;
    padding: 0.3rem 0.8rem;
    font-size: 0.9rem;
    background: var(--card);
    color: var(--text);
    border: 1px solid var(--line);
  }
  .chip.on {
    background: var(--accent);
    color: var(--accent-ink);
    border-color: var(--accent);
  }
  .how {
    margin: 0 0 0.5rem;
    padding-left: 2.2rem;
  }
  .how li + li {
    margin-top: 0.6rem;
  }
</style>
