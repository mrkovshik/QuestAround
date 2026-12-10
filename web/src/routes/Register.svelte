<script lang="ts">
  import { api, ApiError, type Credentials, type GameInfo, type GameMe } from '../lib/api'
  import { setToken } from '../lib/session'
  import { startsAt } from '../lib/format'
  import { router } from '../lib/router.svelte'
  import { account } from '../lib/account.svelte'
  import TopBar from '../components/TopBar.svelte'

  let { code, invite, onAuthed }: { code: string; invite?: string; onAuthed: () => void } = $props()

  let info = $state<GameInfo | null>(null)
  let loadError = $state<string | null>(null)
  let gm = $state<GameMe | null>(null)
  let mode = $state<'choose' | 'create' | 'join'>('choose')
  let busy = $state(false)
  let error = $state<string | null>(null)

  let crewId = $state('') // '' — новая команда
  let teamName = $state('')
  let contact = $state('')
  let inviteCode = $state('')

  $effect(() => {
    if (invite) {
      mode = 'join'
      inviteCode = invite
    }
  })

  $effect(() => {
    api
      .gameInfo(code)
      .then((i) => (info = i))
      .catch((e) => {
        // Игра на соседнем сайте (старая ссылка .online на российскую игру) — туда же, с тем же путём.
        if (e instanceof ApiError && e.code === 'moved' && e.movedTo && /^https:\/\//.test(e.movedTo)) {
          location.replace(e.movedTo.replace(/\/$/, '') + location.pathname + location.search)
          return
        }
        loadError = e instanceof ApiError && e.status === 404 ? 'Игра не найдена' : 'Не удалось загрузить игру — проверьте связь'
      })
  })

  // С учёткой: уже в игре — сразу открываем (в том числе на новом устройстве).
  $effect(() => {
    const t = account.token
    if (!t) {
      gm = null
      return
    }
    api
      .gameMe(t, code)
      .then((g) => {
        gm = g
        if (g.joined) enter(g.joined)
        else if (!crewId && g.free_crews.length) crewId = g.free_crews[0].id
      })
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) account.forget()
      })
  })

  const solo = $derived(info?.participants.mode === 'solo')
  const canCreate = $derived(!!info && info.registration.open && info.status === 'pending')
  const finished = $derived(info?.status === 'finished')

  function enter(cred: Credentials) {
    setToken(code, cred.token)
    // Ссылка-приглашение больше не нужна в адресной строке.
    router.go(`/g/${encodeURIComponent(code)}`, true)
    onAuthed()
  }

  async function act(f: () => Promise<Credentials>) {
    busy = true
    error = null
    try {
      enter(await f())
      void account.refresh() // новая постоянная команда, игра в профиле
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Нет связи с сервером — попробуйте ещё раз'
    } finally {
      busy = false
    }
  }

  function create(e?: SubmitEvent) {
    e?.preventDefault()
    const body = solo ? {} : crewId ? { crew_id: crewId, contact: contact.trim() } : { team_name: teamName.trim(), contact: contact.trim() }
    void act(() => api.createTeam(account.token!, code, body))
  }

  function joinByInvite(e: SubmitEvent) {
    e.preventDefault()
    void act(() => api.join(account.token!, code, { invite_code: inviteCode.trim() }))
  }

  function joinTeam(teamId: string) {
    void act(() => api.join(account.token!, code, { team_id: teamId }))
  }
</script>

<main class="page">
  <TopBar />
  {#if loadError}
    <div class="card">
      <h2>Упс</h2>
      <p>{loadError}</p>
      <button class="secondary" onclick={() => router.go('/')}>К списку игр</button>
    </div>
  {:else if !info}
    <div class="spinner"></div>
  {:else}
    <header class="head">
      <h1>{info.title}</h1>
      {#if info.description}<p class="muted task">{info.description}</p>{/if}
      {#if info.starts_at || info.note}
        <div class="notice small announce">
          {#if info.starts_at}<strong>🗓 {startsAt(info.starts_at)}{info.city ? ` · ${info.city}` : ''}</strong>{/if}
          {#if info.note}<div class="task">{info.note}</div>{/if}
        </div>
      {/if}
      <div class="row wrap">
        {#if info.status === 'running'}<span class="badge warn">Игра идёт</span>{/if}
        {#if finished}<span class="badge bad">Игра завершена</span>{/if}
        {#if !solo}<span class="badge">Команды {info.participants.min_size}–{info.participants.max_size} чел.</span>{/if}
        {#if info.registration.max_teams}
          <span class="badge">Команд: {info.registration.teams} из {info.registration.max_teams}</span>
        {/if}
      </div>
    </header>

    {#if finished}
      <p class="muted">Игра закончилась — записаться уже нельзя.</p>
    {:else if !account.token}
      <div class="card stack">
        <p class="small muted">Чтобы записаться, войдите по почте — это минута. Пароль не нужен.</p>
        {#if canCreate}
          <button class="block" onclick={() => account.login()}>{solo ? 'Участвовать' : 'Записать команду'}</button>
        {:else if info.status === 'pending'}
          <div class="notice">Запись новых команд закрыта.</div>
        {/if}
        {#if !solo}
          <button class="block secondary" onclick={() => account.login()}>Присоединиться к команде</button>
        {/if}
      </div>
    {:else if !gm}
      <div class="spinner"></div>
    {:else if mode === 'choose'}
      <div class="stack">
        {#each gm.my_teams as t (t.id)}
          <button class="block" disabled={busy || !t.joinable} onclick={() => joinTeam(t.id)}>
            Присоединиться к «{t.name}»{t.joinable ? '' : ' — мест нет'}
          </button>
        {/each}
        {#if canCreate}
          {#if solo}
            <button class="block" disabled={busy} onclick={() => create()}>Участвовать</button>
          {:else}
            <button class="block" class:secondary={gm.my_teams.length > 0} onclick={() => (mode = 'create')}>Записать команду</button>
          {/if}
        {:else if info.status === 'pending'}
          <div class="notice">Запись новых команд закрыта — можно вступить в уже записанную.</div>
        {/if}
        {#if !solo}
          <button class="block secondary" onclick={() => (mode = 'join')}>У меня код приглашения</button>
        {/if}
        {#if error}<div class="notice">{error}</div>{/if}
        {#if !solo && !gm.my_teams.length}
          <p class="muted small">Если капитан уже записал вашу постоянную команду, кнопка «Присоединиться» появится здесь сама. Новичкам капитан присылает ссылку-приглашение.</p>
        {/if}
      </div>
    {:else if mode === 'create'}
      <form class="card stack" onsubmit={create}>
        <h2>Записать команду</h2>
        {#if gm.free_crews.length}
          <div class="stack choices">
            {#each gm.free_crews as c (c.id)}
              <label class="row check">
                <input type="radio" name="crew" value={c.id} bind:group={crewId} />
                <span><strong>{c.name}</strong> <span class="muted small">· {c.members.map((m) => m.name).join(', ')}</span></span>
              </label>
            {/each}
            <label class="row check">
              <input type="radio" name="crew" value="" bind:group={crewId} />
              <span>Новая команда</span>
            </label>
          </div>
        {/if}
        {#if !crewId}
          <div>
            <label for="team">Название команды</label>
            <input id="team" bind:value={teamName} maxlength="40" required />
            <p class="muted small">Команда сохранится в профиле — на следующие игры её можно записать одной кнопкой.</p>
          </div>
        {/if}
        <div>
          <label for="contact">Телефон или Telegram для связи с ведущим (необязательно)</label>
          <input id="contact" bind:value={contact} maxlength="60" />
        </div>
        {#if error}<div class="notice">{error}</div>{/if}
        <button class="block" disabled={busy}>{busy ? 'Секунду…' : 'Записать'}</button>
        <button type="button" class="block ghost" onclick={() => ((mode = 'choose'), (error = null))}>Назад</button>
      </form>
    {:else}
      <form class="card stack" onsubmit={joinByInvite}>
        <h2>Вступить в команду</h2>
        <div>
          <label for="inv">Код приглашения от капитана</label>
          <input id="inv" bind:value={inviteCode} autocapitalize="characters" autocomplete="off" required />
        </div>
        {#if error}<div class="notice">{error}</div>{/if}
        <button class="block" disabled={busy}>{busy ? 'Секунду…' : 'Вступить'}</button>
        <button type="button" class="block ghost" onclick={() => ((mode = 'choose'), (error = null))}>Назад</button>
      </form>
    {/if}
    {#if account.me && !finished}
      <p class="muted small who">Вы вошли как {account.me.account.name} ({account.me.account.email})</p>
    {/if}
  {/if}
</main>

<style>
  .announce {
    margin: 0.5rem 0 0.75rem;
  }
  .announce .task {
    font-size: inherit;
    margin-top: 0.2rem;
  }
  .head {
    margin: 1rem 0 1.25rem;
  }
  .choices label {
    align-items: flex-start;
    gap: 0.5rem;
  }
  .choices input {
    width: auto;
    flex: none;
    margin-top: 0.2rem;
  }
  .who {
    margin-top: 1.25rem;
  }
  #inv {
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }
</style>
