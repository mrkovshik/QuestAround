<script lang="ts">
  import { account } from '../lib/account.svelte'
  import { router } from '../lib/router.svelte'

  function nav(e: MouseEvent, path: string) {
    e.preventDefault()
    router.go(path)
  }
</script>

<nav class="top">
  <a href="/" class="brand" onclick={(e) => nav(e, '/')}>
    <img src="/icon.svg" alt="" width="28" height="28" />
    QuestAround
  </a>
  {#if account.token}
    <a href="/me" class="who" onclick={(e) => nav(e, '/me')}>{account.me?.account.name || 'Профиль'}</a>
  {:else}
    <a href="/login" class="who" onclick={(e) => (e.preventDefault(), account.login(router.route.page === 'home' ? '/me' : undefined))}>Войти</a>
  {/if}
</nav>

<style>
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.9rem 0 0.4rem;
  }
  a {
    color: inherit;
    text-decoration: none;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-weight: 700;
  }
  .brand img {
    border-radius: 7px;
  }
  .who {
    font-weight: 600;
    color: var(--accent);
    max-width: 50%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
