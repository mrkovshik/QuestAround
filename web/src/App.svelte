<script lang="ts">
  import { router } from './lib/router.svelte'
  import { getToken } from './lib/session'
  import Home from './routes/Home.svelte'
  import Register from './routes/Register.svelte'
  import Game from './routes/Game.svelte'
  import Login from './routes/Login.svelte'
  import Me from './routes/Me.svelte'
  import CrewInvite from './routes/CrewInvite.svelte'
  import Privacy from './routes/Privacy.svelte'
  import { account } from './lib/account.svelte'

  // Пересчитывается при смене маршрута и после входа/выхода.
  let authVersion = $state(0)
  const token = $derived.by(() => {
    authVersion
    const r = router.route
    return r.page === 'game' ? getToken(r.code) : null
  })
</script>

{#if router.route.page === 'admin'}
  <!-- Админка — отдельным чанком: игрокам её код не грузится. -->
  {#await import('./admin/Admin.svelte') then { default: Admin }}
    <Admin />
  {/await}
{:else if router.route.page === 'home'}
  <Home />
{:else if router.route.page === 'login'}
  {#key router.route.next}<Login next={router.route.next} />{/key}
{:else if router.route.page === 'me'}
  <Me />
{:else if router.route.page === 'crew'}
  <CrewInvite invite={router.route.invite} />
{:else if router.route.page === 'privacy'}
  <Privacy />
{:else if token}
  {#key router.route.code + token}
    <Game
      code={router.route.code}
      {token}
      onLogout={() => {
        authVersion++
        // С учёткой страница игры сразу открыла бы её снова — уходим на главную.
        if (account.token) router.go('/')
      }}
    />
  {/key}
{:else}
  <Register code={router.route.code} invite={router.route.invite} onAuthed={() => authVersion++} />
{/if}
