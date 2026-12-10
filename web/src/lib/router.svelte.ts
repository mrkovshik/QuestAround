// Минимальный роутер на History API.
//   /                         — игры
//   /g/КОД                    — игра: запись или экран игры
//   /g/КОД/join/ИНВАЙТ        — вступление в команду игры по ссылке
//   /login?next=…             — вход по почте
//   /me                       — профиль: игры и команды
//   /t/ИНВАЙТ                 — приглашение в постоянную команду
//   /privacy                  — обработка персональных данных
//   /admin, /admin/runs/ID    — ведущий
//   /admin/scenarios/new      — конструктор: новый сценарий
//   /admin/scenarios/ID       — конструктор: правка версии ID

export type Route =
  | { page: 'home' }
  | { page: 'login'; next: string }
  | { page: 'me' }
  | { page: 'privacy' }
  | { page: 'crew'; invite: string }
  | { page: 'game'; code: string; invite?: string }
  | { page: 'admin'; runId?: string; scenario?: string }

function parse(path: string, search = location.search): Route {
  const a = path.match(/^\/admin(?:\/runs\/([^/]+))?\/?$/)
  if (a) return { page: 'admin', runId: a[1] }
  const sc = path.match(/^\/admin\/scenarios\/([^/]+)\/?$/)
  if (sc) return { page: 'admin', scenario: sc[1] }
  const m = path.match(/^\/g\/([^/]+)(?:\/join\/([^/]+))?\/?$/)
  if (m) return { page: 'game', code: decodeURIComponent(m[1]).toUpperCase(), invite: m[2] && decodeURIComponent(m[2]).toUpperCase() }
  const t = path.match(/^\/t\/([^/]+)\/?$/)
  if (t) return { page: 'crew', invite: decodeURIComponent(t[1]).toUpperCase() }
  if (/^\/login\/?$/.test(path)) {
    const next = new URLSearchParams(search).get('next') ?? '/'
    return { page: 'login', next: next.startsWith('/') && !next.startsWith('//') ? next : '/' }
  }
  if (/^\/me\/?$/.test(path)) return { page: 'me' }
  if (/^\/privacy\/?$/.test(path)) return { page: 'privacy' }
  return { page: 'home' }
}

class Router {
  route = $state<Route>(parse(location.pathname))

  constructor() {
    addEventListener('popstate', () => (this.route = parse(location.pathname)))
  }

  go(path: string, replace = false) {
    if (replace) history.replaceState(null, '', path)
    else history.pushState(null, '', path)
    const u = new URL(path, location.origin)
    this.route = parse(u.pathname, u.search)
  }
}

export const router = new Router()
