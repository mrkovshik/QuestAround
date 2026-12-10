<script lang="ts">
  import { api, ApiError, type Crew } from '../lib/api'
  import { account } from '../lib/account.svelte'
  import { router } from '../lib/router.svelte'
  import { setToken } from '../lib/session'
  import { startsAt } from '../lib/format'
  import TopBar from '../components/TopBar.svelte'

  let error = $state<string | null>(null)
  let busy = $state(false)
  let name = $state('')
  let editingName = $state(false)
  let newCrew = $state('')
  let copied = $state('')
  let renaming = $state<string | null>(null)
  let crewName = $state('')

  $effect(() => {
    if (!account.token) account.login('/me')
    else void account.refresh()
  })

  const me = $derived(account.me)

  async function run(f: () => Promise<unknown>) {
    busy = true
    error = null
    try {
      await f()
      await account.refresh()
      return true
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Нет связи с сервером — попробуйте ещё раз'
      return false
    } finally {
      busy = false
    }
  }

  const t = () => account.token!

  async function saveName(e: SubmitEvent) {
    e.preventDefault()
    if (await run(() => api.updateMe(t(), name.trim()))) editingName = false
  }

  async function addCrew(e: SubmitEvent) {
    e.preventDefault()
    if (await run(() => api.createCrew(t(), newCrew.trim()))) newCrew = ''
  }

  async function rename(e: SubmitEvent, c: Crew) {
    e.preventDefault()
    if (await run(() => api.renameCrew(t(), c.id, crewName.trim()))) renaming = null
  }

  function leave(c: Crew) {
    const last = c.members.length === 1
    if (!confirm(last ? `Вы последний в «${c.name}» — команда будет удалена. Выйти?` : `Выйти из команды «${c.name}»?`)) return
    void run(() => api.removeCrewMember(t(), c.id, me!.account.id))
  }

  function kick(c: Crew, m: Crew['members'][number]) {
    if (confirm(`Убрать ${m.name} из «${c.name}»?`)) void run(() => api.removeCrewMember(t(), c.id, m.id))
  }

  function makeCaptain(c: Crew, m: Crew['members'][number]) {
    if (confirm(`Сделать ${m.name} капитаном «${c.name}»? Записывать команду на игры сможет только новый капитан.`))
      void run(() => api.setCrewCaptain(t(), c.id, m.id))
  }

  function rotate(c: Crew) {
    if (confirm('Старая ссылка-приглашение перестанет работать. Продолжить?')) void run(() => api.rotateCrewInvite(t(), c.id))
  }

  const inviteURL = (c: Crew) => `${location.origin}/t/${c.invite}`

  async function share(c: Crew) {
    const url = inviteURL(c)
    const text = `Вступай в команду «${c.name}» в QuestAround`
    if (navigator.share) {
      try {
        await navigator.share({ title: c.name, text, url })
        return
      } catch {
        /* отменили — копируем */
      }
    }
    try {
      await navigator.clipboard.writeText(url)
      copied = c.id
      setTimeout(() => (copied = ''), 2000)
    } catch {
      prompt('Ссылка-приглашение:', url)
    }
  }

  function openGame(code: string, token: string) {
    setToken(code, token)
    router.go(`/g/${encodeURIComponent(code)}`)
  }

  async function logout() {
    await account.signOut()
    router.go('/')
  }

  const statusText: Record<string, string> = { pending: 'скоро старт', running: 'идёт', finished: 'завершена' }
</script>

<main class="page">
  <TopBar />
  {#if !me}
    <div class="spinner"></div>
  {:else}
    <section class="card stack">
      {#if editingName}
        <form class="row" onsubmit={saveName}>
          <input class="grow" bind:value={name} maxlength="40" required />
          <button disabled={busy}>Сохранить</button>
        </form>
      {:else}
        <div class="row between">
          <h1>{me.account.name}</h1>
          <button class="ghost small" onclick={() => ((name = me.account.name), (editingName = true))}>Изменить имя</button>
        </div>
      {/if}
      <div class="row between">
        <span class="muted">{me.account.email}</span>
        <button class="ghost small" onclick={logout}>Выйти</button>
      </div>
    </section>

    {#if error}<div class="notice gap">{error}</div>{/if}

    <section>
      <h2>Мои команды</h2>
      <div class="stack">
        {#each me.crews as c (c.id)}
          <div class="card stack">
            {#if renaming === c.id}
              <form class="row" onsubmit={(e) => rename(e, c)}>
                <input class="grow" bind:value={crewName} maxlength="40" required />
                <button disabled={busy}>OK</button>
                <button type="button" class="ghost" onclick={() => (renaming = null)}>✕</button>
              </form>
            {:else}
              <div class="row between">
                <strong class="crew">{c.name}</strong>
                {#if c.captain}
                  <button class="ghost small" onclick={() => ((renaming = c.id), (crewName = c.name))}>Переименовать</button>
                {/if}
              </div>
            {/if}
            <ul class="members">
              {#each c.members as m (m.id)}
                <li class="row between">
                  <span class="row">{m.name}{#if m.captain}<span class="badge ok">капитан</span>{/if}{#if m.id === me.account.id}<span class="muted small">(вы)</span>{/if}</span>
                  {#if c.captain && m.id !== me.account.id}
                    <span class="row">
                      <button class="ghost small" onclick={() => makeCaptain(c, m)}>Капитан</button>
                      <button class="ghost small" onclick={() => kick(c, m)}>Убрать</button>
                    </span>
                  {/if}
                </li>
              {/each}
            </ul>
            {#if c.invite}
              <div class="row wrap">
                <button class="secondary" onclick={() => share(c)}>{copied === c.id ? 'Ссылка скопирована' : 'Пригласить в команду'}</button>
                {#if c.captain}<button class="ghost small" onclick={() => rotate(c)}>Новая ссылка</button>{/if}
              </div>
            {/if}
            <div><button class="ghost small danger-text" onclick={() => leave(c)}>Выйти из команды</button></div>
          </div>
        {/each}
        <form class="card row" onsubmit={addCrew}>
          <input class="grow" bind:value={newCrew} maxlength="40" placeholder="Новая команда" required />
          <button disabled={busy || !newCrew.trim()}>Создать</button>
        </form>
        <p class="muted small">Капитан записывает команду на игру одной кнопкой, а участники потом присоединяются к ней на странице игры — без кодов.</p>
      </div>
    </section>

    <section>
      <h2>Мои игры</h2>
      {#if !me.games.length}
        <p class="muted">Пока ни одной. <a href="/" onclick={(e) => (e.preventDefault(), router.go('/'))}>Выбрать игру</a></p>
      {:else}
        <div class="stack">
          {#each me.games as g (g.code)}
            <button class="game card" onclick={() => openGame(g.code, g.token)}>
              <strong>{g.title}</strong>
              <span class="muted small">
                «{g.team}» · {statusText[g.status] ?? g.status}{g.starts_at ? ` · ${startsAt(g.starts_at)}` : ''}
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</main>

<style>
  section {
    margin-top: 1.5rem;
  }
  section:first-of-type {
    margin-top: 1rem;
  }
  h1 {
    margin: 0;
    font-size: 1.4rem;
  }
  h2 {
    font-size: 1.1rem;
    margin: 0 0 0.6rem;
  }
  .between {
    justify-content: space-between;
  }
  .crew {
    font-size: 1.1rem;
  }
  .members {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .members li {
    padding: 0.3rem 0;
    border-top: 1px solid var(--line);
  }
  .members li:first-child {
    border-top: 0;
  }
  button.small {
    font-size: 0.85rem;
    padding: 0.25rem 0.5rem;
  }
  .danger-text {
    color: var(--bad);
  }
  .gap {
    margin-top: 1rem;
  }
  .game {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.25rem;
    width: 100%;
    text-align: left;
    font: inherit;
    color: inherit;
    border: 1px solid var(--line);
  }
</style>
