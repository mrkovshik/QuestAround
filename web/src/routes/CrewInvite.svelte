<script lang="ts">
  import { api, ApiError } from '../lib/api'
  import { account } from '../lib/account.svelte'
  import { router } from '../lib/router.svelte'
  import TopBar from '../components/TopBar.svelte'

  let { invite }: { invite: string } = $props()

  let crew = $state<{ name: string; members: string[] } | null>(null)
  let error = $state<string | null>(null)
  let busy = $state(false)

  $effect(() => {
    api
      .crewInvite(invite)
      .then((c) => (crew = c))
      .catch((e) => (error = e instanceof ApiError && e.status === 404 ? 'Приглашение не найдено — возможно, капитан сменил ссылку.' : 'Нет связи с сервером'))
  })

  const already = $derived(!!account.me?.crews.some((c) => c.invite === invite))

  async function join() {
    busy = true
    error = null
    try {
      await api.joinCrew(account.token!, invite)
      await account.refresh()
      router.go('/me', true)
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Нет связи с сервером — попробуйте ещё раз'
    } finally {
      busy = false
    }
  }
</script>

<main class="page">
  <TopBar />
  {#if error && !crew}
    <div class="card"><p>{error}</p></div>
  {:else if !crew}
    <div class="spinner"></div>
  {:else}
    <div class="card stack">
      <p class="muted small">Приглашение в команду</p>
      <h1>{crew.name}</h1>
      <p>В составе: {crew.members.join(', ')}</p>
      {#if error}<div class="notice">{error}</div>{/if}
      {#if already}
        <div class="notice">Вы уже в этой команде.</div>
        <button class="block secondary" onclick={() => router.go('/me')}>Мои команды</button>
      {:else if account.token}
        <button class="block" disabled={busy} onclick={join}>Вступить в команду</button>
      {:else}
        <button class="block" onclick={() => account.login()}>Войти и вступить</button>
      {/if}
      <p class="muted small">Когда капитан запишет команду на игру, на странице игры у вас появится кнопка «Присоединиться».</p>
    </div>
  {/if}
</main>

<style>
  h1 {
    margin: 0;
  }
  .card {
    margin-top: 1rem;
  }
</style>
