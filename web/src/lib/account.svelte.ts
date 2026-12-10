// Учётка игрока: токен сессии в localStorage, профиль — с сервера.

import { api, ApiError, type Me } from './api'
import { router } from './router.svelte'

const KEY = 'qa:account'

function load(): string | null {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

class AccountState {
  token = $state<string | null>(load())
  me = $state<Me | null>(null)
  /** профиль ещё грузится (есть токен, но нет me) */
  loading = $state(false)

  constructor() {
    if (this.token) void this.refresh()
  }

  async refresh(): Promise<Me | null> {
    if (!this.token) {
      this.me = null
      return null
    }
    this.loading = true
    try {
      this.me = await api.me(this.token)
      return this.me
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) this.forget()
      return null
    } finally {
      this.loading = false
    }
  }

  async signIn(token: string) {
    this.token = token
    try {
      localStorage.setItem(KEY, token)
    } catch {
      /* приватный режим: живём до закрытия вкладки */
    }
    await this.refresh()
  }

  forget() {
    this.token = null
    this.me = null
    try {
      localStorage.removeItem(KEY)
    } catch {
      /* ignore */
    }
  }

  async signOut() {
    const t = this.token
    this.forget()
    if (t) await api.logout(t).catch(() => {})
  }

  /** На страницу входа; после входа — обратно сюда (или на next). */
  login(next = location.pathname + location.search) {
    router.go('/login?next=' + encodeURIComponent(next))
  }
}

export const account = new AccountState()
