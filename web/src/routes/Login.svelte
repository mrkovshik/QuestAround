<script lang="ts">
  import { api, ApiError } from '../lib/api'
  import { account } from '../lib/account.svelte'
  import { router } from '../lib/router.svelte'
  import TopBar from '../components/TopBar.svelte'

  let { next }: { next: string } = $props()

  let step = $state<'email' | 'code' | 'name'>('email')
  let email = $state('')
  let consent = $state(false)
  let code = $state('')
  let name = $state('')
  let busy = $state(false)
  let error = $state<string | null>(null)
  let resendAt = $state(0)
  let now = $state(Date.now())

  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })
  const resendIn = $derived(Math.max(0, Math.ceil((resendAt - now) / 1000)))

  // Уже вошли — сразу дальше.
  $effect(() => {
    if (account.token && account.me && step === 'email') finish()
  })

  function message(e: unknown): string {
    return e instanceof ApiError ? e.message : 'Нет связи с сервером — попробуйте ещё раз'
  }

  async function sendCode(e?: SubmitEvent) {
    e?.preventDefault()
    busy = true
    error = null
    try {
      const r = await api.authCode(email.trim(), consent)
      resendAt = Date.now() + r.resend_after * 1000
      step = 'code'
      code = ''
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  async function verify(e?: SubmitEvent) {
    e?.preventDefault()
    busy = true
    error = null
    try {
      const r = await api.authVerify(email.trim(), code)
      await account.signIn(r.token)
      if (!r.account.name) step = 'name'
      else finish()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  async function saveName(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = null
    try {
      await api.updateMe(account.token!, name.trim())
      await account.refresh()
      finish()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  function finish() {
    router.go(next, true)
  }

  // Код из 6 цифр введён полностью — проверяем сразу (каждый вариант один раз).
  let tried = ''
  $effect(() => {
    const c = code.replace(/\s/g, '')
    if (step === 'code' && /^\d{6}$/.test(c) && c !== tried) {
      tried = c
      void verify()
    }
  })
</script>

<main class="page">
  <TopBar />
  <h1>Вход</h1>

  {#if step === 'email'}
    <form class="card stack" onsubmit={sendCode}>
      <p class="muted small">Пароль не нужен: пришлём на почту код из 6 цифр. Первый вход создаёт профиль — в нём ваши игры и команды.</p>
      <div>
        <label for="email">Почта</label>
        <input id="email" type="email" bind:value={email} autocomplete="email" inputmode="email" required />
      </div>
      <label class="row check small">
        <input type="checkbox" bind:checked={consent} />
        <span>Согласен(на) на <a href="/privacy" target="_blank">обработку персональных данных</a></span>
      </label>
      {#if error}<div class="notice">{error}</div>{/if}
      <button class="block" disabled={busy || !email.trim() || !consent}>{busy ? 'Отправляем…' : 'Получить код'}</button>
    </form>
  {:else if step === 'code'}
    <form class="card stack" onsubmit={verify}>
      <p>Код отправлен на <strong>{email.trim()}</strong>. Письмо может попасть в «Спам».</p>
      <div>
        <label for="code">Код из письма</label>
        <input id="code" class="code" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" required />
      </div>
      {#if error}<div class="notice">{error}</div>{/if}
      <button class="block" disabled={busy}>{busy ? 'Проверяем…' : 'Войти'}</button>
      <div class="row wrap between small">
        <button type="button" class="ghost" onclick={() => ((step = 'email'), (error = null))}>Другая почта</button>
        <button type="button" class="ghost" disabled={busy || resendIn > 0} onclick={() => sendCode()}>
          {resendIn > 0 ? `Отправить снова через ${resendIn} с` : 'Отправить снова'}
        </button>
      </div>
    </form>
  {:else}
    <form class="card stack" onsubmit={saveName}>
      <p>Как вас зовут? Имя увидят ведущий и ваша команда.</p>
      <div>
        <label for="name">Имя</label>
        <input id="name" bind:value={name} maxlength="40" autocomplete="given-name" required />
      </div>
      {#if error}<div class="notice">{error}</div>{/if}
      <button class="block" disabled={busy || !name.trim()}>Готово</button>
    </form>
  {/if}
</main>

<style>
  h1 {
    margin: 1rem 0;
  }
  .code {
    font-size: 1.5rem;
    letter-spacing: 0.3em;
    text-align: center;
    font-weight: 700;
  }
  .between {
    justify-content: space-between;
  }
  .check {
    align-items: flex-start;
    gap: 0.5rem;
  }
  .check input {
    width: auto;
    flex: none;
    margin-top: 0.15rem;
  }
</style>
