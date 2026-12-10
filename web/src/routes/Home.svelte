<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type PublicGame } from '../lib/api'
  import { router } from '../lib/router.svelte'
  import { myGames, setToken } from '../lib/session'
  import { startsAt } from '../lib/format'
  import { account } from '../lib/account.svelte'
  import TopBar from '../components/TopBar.svelte'

  type Mine = { code: string; title: string; status: string; starts_at?: string; team?: string; token?: string }

  let games = $state<PublicGame[] | null>(null)
  let gamesFailed = $state(false)
  let legacy = $state<Mine[]>([])
  // С учёткой — игры из профиля (с любого устройства); без — с этого браузера.
  const mine = $derived<Mine[]>(
    account.token
      ? (account.me?.games ?? []).filter((g) => g.status !== 'finished' || recent(g.starts_at)).slice(0, 5)
      : legacy,
  )

  function recent(iso?: string) {
    return !!iso && Date.now() - new Date(iso).getTime() < 14 * 24 * 3600 * 1000
  }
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

  function open(c: string, token?: string) {
    if (token) setToken(c, token)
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
    if (account.token) {
      void account.refresh()
      return
    }
    // Без учётки — последние игры с этого устройства (игроки, записанные до учёток).
    const codes = myGames().slice(0, 5)
    Promise.all(
      codes.map((c) =>
        api
          .gameInfo(c)
          .then((i): Mine => ({ code: c, title: i.title, status: i.status, starts_at: i.starts_at }))
          .catch(() => null),
      ),
    ).then((list) => (legacy = list.filter((m) => m !== null)))
  })
</script>

<main class="page">
  <TopBar />
  <div class="hero">
    <h1>Городские квесты</h1>
    <p class="muted">На велосипеде и пешком: командой по улицам, загадки, локации, кто быстрее.</p>
  </div>

  {#if mine.length}
    <section>
      <h2>Мои игры</h2>
      <div class="stack">
        {#each mine as m (m.code)}
          <button class="game card" onclick={() => open(m.code, m.token)}>
            <span class="title">{m.title}</span>
            <span class="row wrap">
              {#if m.status === 'running'}<span class="badge warn">Идёт — продолжить</span>
              {:else if m.status === 'finished'}<span class="badge">Завершена — результаты</span>
              {:else}<span class="badge ok">Скоро старт</span>{/if}
              {#if m.team}<span class="muted small">«{m.team}»</span>{/if}
              {#if m.starts_at && m.status === 'pending'}<span class="muted small">{startsAt(m.starts_at)}</span>{/if}
            </span>
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <section>
    <h2>Игры</h2>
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
        {shown.length ? 'Других открытых игр пока нет.' : 'Сейчас анонсов нет.'} Следите за новостями организаторов.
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
      <li><strong>Войдите по почте и запишите команду.</strong> Выберите игру выше. Команда сохранится в профиле: друзья вступают в неё по ссылке, а на следующие игры её можно записать одной кнопкой.</li>
      <li><strong>Старт.</strong> В назначенное время открывается первое задание — загадка, место на карте или фото-задание.</li>
      <li><strong>Ищите и отвечайте.</strong> Добирайтесь до точек на велосипеде или пешком, вводите коды и ответы прямо в браузере. Застряли — берите подсказку.</li>
      <li><strong>Финиш.</strong> Побеждает команда с лучшим результатом с учётом штрафов и бонусов. Таблица результатов — после игры.</li>
    </ol>
    <p class="muted small">Приложение ставить не нужно: всё работает в браузере телефона. Можно добавить на главный экран.</p>
  </section>
</main>

<style>
  .hero {
    margin: 1.25rem 0 0.5rem;
  }
  .hero h1 {
    margin: 0 0 0.25rem;
  }
  section {
    margin-top: 1.75rem;
  }
  h2 {
    font-size: 1.1rem;
    margin: 0 0 0.6rem;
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
