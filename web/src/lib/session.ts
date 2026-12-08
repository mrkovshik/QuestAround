// Токен игрока хранится в localStorage отдельно для каждой игры.

const prefix = 'qa:token:'
const key = (code: string) => prefix + code.toUpperCase()
const joinedKey = (code: string) => `qa:joined:${code.toUpperCase()}`

export function getToken(code: string): string | null {
  try {
    return localStorage.getItem(key(code))
  } catch {
    return null
  }
}

export function setToken(code: string, token: string) {
  try {
    localStorage.setItem(key(code), token)
    localStorage.setItem(joinedKey(code), String(Date.now()))
  } catch {
    // приватный режим Safari: живём без сохранения
  }
}

export function clearToken(code: string) {
  try {
    localStorage.removeItem(key(code))
    localStorage.removeItem(joinedKey(code))
  } catch {
    /* ignore */
  }
}

/** Игры, в которые вступали с этого устройства: новые сверху. */
export function myGames(): string[] {
  try {
    const out: { code: string; at: number }[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (!k?.startsWith(prefix)) continue
      const code = k.slice(prefix.length)
      out.push({ code, at: Number(localStorage.getItem(joinedKey(code)) ?? 0) })
    }
    return out.sort((a, b) => b.at - a.at).map((g) => g.code)
  } catch {
    return []
  }
}
