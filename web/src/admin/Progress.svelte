<script lang="ts">
  // Сетка прохождения: строки — команды, колонки — уровни сценария.
  // В клетке — что команда сделала на уровне, где она сейчас и что у неё впереди.
  import { clock } from '../lib/format'
  import type { DashTeam, LevelProgress } from './adminApi'
  import type { RunLive } from './runLive.svelte'
  import { ago, since, TEAM_STATUS } from './time'

  let { live, onOpen }: { live: RunLive; onOpen: (teamId: string) => void } = $props()

  const d = $derived(live.dash!)
  const timeMode = $derived(d.scoring_mode === 'time')

  const dur = (lp: LevelProgress) =>
    lp.completed_at ? (Date.parse(lp.completed_at) - Date.parse(lp.opened_at)) / 1000 : since(lp.opened_at, live.now)

  // Прогресс команды по уровням (id → состояние).
  const byTeam = $derived(new Map(d.teams.map((t) => [t.id, new Map(t.levels.map((l) => [l.level_id, l]))])))

  // Статистика по колонкам: сколько прошли, среднее время честного прохождения, сколько сейчас на уровне, сколько слили.
  const stats = $derived.by(() => {
    const m = new Map<string, { done: number; avg: number; now: number; skipped: number; hints: number }>()
    for (const lv of d.levels) {
      let done = 0, sum = 0, n = 0, now = 0, skipped = 0, hints = 0
      for (const t of d.teams) {
        const lp = byTeam.get(t.id)?.get(lv.id)
        if (!lp) continue
        hints += lp.hints_opened
        if (lp.completed_at) {
          done++
          if (lp.skipped) skipped++
          else {
            sum += dur(lp)
            n++
          }
        } else if (t.status === 'playing') now++
      }
      m.set(lv.id, { done, avg: n ? sum / n : 0, now, skipped, hints })
    }
    return m
  })

  // «Застряли»: дольше полутора средних по уровню (не меньше 10 минут), без статистики — дольше 25 минут.
  function heat(levelId: string, sec: number): '' | 'warm' | 'hot' {
    const avg = stats.get(levelId)?.avg ?? 0
    const base = avg ? Math.max(avg, 10 * 60) : 25 * 60
    if (sec > base * (avg ? 2.5 : 1.6)) return 'hot'
    if (sec > base * (avg ? 1.5 : 1)) return 'warm'
    return ''
  }

  const rank = $derived(new Map(d.standings.map((s) => [s.team_id, s.rank])))

  let order = $state<'progress' | 'slot'>('progress')
  const teams = $derived.by(() => {
    const list = [...d.teams]
    if (order === 'progress') list.sort((a, b) => (rank.get(a.id) ?? 999) - (rank.get(b.id) ?? 999) || a.slot - b.slot)
    else list.sort((a, b) => a.slot - b.slot)
    return list
  })

  function elapsed(t: DashTeam): number {
    if (t.status !== 'playing' || !t.started_at) return t.elapsed_sec
    return since(t.started_at, live.now) + t.penalty_sec - t.bonus_sec
  }

  // Номер уровня в маршруте команды (1…N); 0 — уровень не в её маршруте.
  const pos = (t: DashTeam, id: string) => (t.route?.length ? t.route.indexOf(id) + 1 : 0)

  const left = (iso?: string) => (iso ? Math.max(0, (Date.parse(iso) - live.now) / 1000) : 0)
</script>

<section class="card">
  <div class="row wrap bar">
    <div class="legend small grow">
      <span class="sw done"></span> пройден (время на уровне)
      <span class="sw cur"></span> сейчас здесь
      <span class="sw warm"></span> дольше обычного
      <span class="sw hot"></span> застряли
      <span class="sw skip"></span> слит
      <span class="sw ahead"></span> впереди (номер в маршруте)
    </div>
    <label class="row" for="porder">Порядок
      <select id="porder" bind:value={order}>
        <option value="progress">по месту</option>
        <option value="slot">как стартовали</option>
      </select>
    </label>
  </div>

  {#if d.teams.length === 0}
    <p class="muted">Команд пока нет.</p>
  {:else}
    <div class="scroll">
      <table class="grid">
        <thead>
          <tr>
            <th class="team">Команда</th>
            {#each d.levels as lv, i (lv.id)}
              {@const st = stats.get(lv.id)}
              <th class="lv" title={lv.title}>
                <div class="lt"><span class="muted">{i + 1}.</span> {lv.title}</div>
                {#if st}
                  <div class="ls small muted">
                    ✓ {st.done}/{d.teams.length}{#if st.avg} · ⌀ {clock(st.avg)}{/if}
                  </div>
                  {#if st.now || st.skipped}
                    <div class="ls small">
                      {#if st.now}<span class="cur-t">▶ {st.now}</span>{/if}
                      {#if st.skipped}<span class="skip-t">слили {st.skipped}</span>{/if}
                    </div>
                  {/if}
                {/if}
              </th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#each teams as t (t.id)}
            {@const prog = byTeam.get(t.id)}
            {@const cur = t.current.map((c) => c.level_id)}
            {@const curHeat = t.current.reduce((h, c) => (heat(c.level_id, dur(c)) === 'hot' ? 'hot' : h || heat(c.level_id, dur(c))), '' as '' | 'warm' | 'hot')}
            <tr>
              <td class="team" onclick={() => onOpen(t.id)}>
                <div class="row nm">
                  {#if rank.get(t.id) && t.status !== 'registered' && t.status !== 'scheduled'}<span class="rk">{rank.get(t.id)}</span>{/if}
                  <strong class="grow">{t.name}</strong>
                  {#if curHeat}<span class="flag {curHeat}" title="Дольше обычного на уровне">!</span>{/if}
                </div>
                <div class="small muted">
                  <span class="badge {TEAM_STATUS[t.status]?.[1] ?? ''}">{TEAM_STATUS[t.status]?.[0] ?? t.status}</span>
                  {t.levels_done}/{d.levels_total}
                  {#if t.started_at}· {clock(elapsed(t))}{/if}
                  {#if !timeMode}· {t.points} б.{/if}
                </div>
                {#if t.status === 'playing' && t.last_activity}
                  <div class="small muted">активность {ago(t.last_activity, live.now)}</div>
                {/if}
              </td>
              {#each d.levels as lv (lv.id)}
                {@const lp = prog?.get(lv.id)}
                {@const p = pos(t, lv.id)}
                {#if lp?.completed_at}
                  <td class="c {lp.skipped ? 'skip' : 'done'}" onclick={() => onOpen(t.id)} title="Открыт {new Date(lp.opened_at).toLocaleTimeString('ru-RU')} · пройден {new Date(lp.completed_at).toLocaleTimeString('ru-RU')}">
                    <div class="main">{lp.skipped ? 'слит' : '✓'} {clock(dur(lp))}</div>
                    <div class="marks small">
                      {#if lp.hints_opened}<span title="Подсказок открыто">💡{lp.hints_opened}</span>{/if}
                      {#if lp.location}<span title="Слита локация">📍</span>{/if}
                      {#if lp.wrong}<span title="Неверных ответов">✗{lp.wrong}</span>{/if}
                      {#if lp.bonuses_total}<span title="Бонусы">★{lp.bonuses_done ?? 0}/{lp.bonuses_total}</span>{/if}
                    </div>
                  </td>
                {:else if lp && cur.includes(lv.id) && t.status === 'playing'}
                  {@const sec = dur(lp)}
                  <td class="c cur {heat(lv.id, sec)}" onclick={() => onOpen(t.id)}>
                    <div class="main">▶ {clock(sec)}</div>
                    <div class="marks small">
                      {#if lp.required > 1}<span title="Секторы">{lp.solved}/{lp.required}</span>{/if}
                      {#if lp.hints_total}<span title="Подсказки">💡{lp.hints_opened}/{lp.hints_total}</span>{/if}
                      {#if lp.location}<span title="Слита локация">📍</span>{/if}
                      {#if lp.wrong}<span title="Неверных ответов">✗{lp.wrong}</span>{/if}
                      {#if lp.pending}<span class="pend" title="Ждут проверки">⏳{lp.pending}</span>{/if}
                      {#if lp.bonuses_total}<span title="Бонусы">★{lp.bonuses_done ?? 0}/{lp.bonuses_total}</span>{/if}
                    </div>
                    {#if lp.next_hint_at && left(lp.next_hint_at) > 0}
                      <div class="small muted">подсказка через {clock(left(lp.next_hint_at))}</div>
                    {/if}
                  </td>
                {:else if lp}
                  <!-- открыт, но команда уже не играет (финиш по времени и т.п.) -->
                  <td class="c open" onclick={() => onOpen(t.id)}><div class="main muted">не пройден</div></td>
                {:else if p > 0}
                  <td class="c ahead"><span class="muted">№{p}</span></td>
                {:else}
                  <td class="c none">{t.route?.length ? '—' : ''}</td>
                {/if}
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="small muted">
      ⌀ — среднее время на уровне у команд, прошедших его без слива. «Дольше обычного» — полтора среднего (без статистики —
      25 минут), «застряли» — два с половиной. Нажмите на команду — откроется её карточка.
    </p>
  {/if}
</section>

<style>
  .bar {
    margin-bottom: 0.75rem;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem 0.9rem;
    align-items: center;
  }
  .sw {
    display: inline-block;
    width: 0.9rem;
    height: 0.9rem;
    border-radius: 3px;
    vertical-align: -2px;
    margin-right: 0.2rem;
    border: 1px solid var(--line);
  }
  .scroll {
    overflow-x: auto;
    max-width: 100%;
  }
  table.grid {
    border-collapse: separate;
    border-spacing: 3px;
    min-width: 100%;
  }
  th,
  td {
    vertical-align: top;
    text-align: left;
  }
  th.lv {
    min-width: 7.5rem;
    max-width: 10rem;
    font-weight: 600;
    padding: 0.3rem 0.4rem;
  }
  .lt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ls {
    font-weight: 400;
    white-space: nowrap;
  }
  th.team,
  td.team {
    position: sticky;
    left: 0;
    z-index: 1;
    background: var(--card, #fff);
    min-width: 12rem;
    padding: 0.35rem 0.5rem;
  }
  td.team {
    cursor: pointer;
    border-radius: 8px;
  }
  td.team:hover {
    background: var(--accent-soft);
  }
  .nm {
    gap: 0.35rem;
  }
  .rk {
    font-weight: 700;
    color: var(--muted, #888);
    min-width: 1.2rem;
  }
  .flag {
    display: inline-grid;
    place-items: center;
    width: 1.2rem;
    height: 1.2rem;
    border-radius: 50%;
    color: #fff;
    font-weight: 800;
    font-size: 0.8rem;
  }
  .flag.warm {
    background: #e0a020;
  }
  .flag.hot {
    background: var(--bad);
  }
  td.c {
    padding: 0.35rem 0.45rem;
    border-radius: 8px;
    font-variant-numeric: tabular-nums;
    cursor: default;
  }
  td.c.done,
  td.c.skip,
  td.c.cur,
  td.c.open {
    cursor: pointer;
  }
  .main {
    font-weight: 600;
    white-space: nowrap;
  }
  .marks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.1rem 0.45rem;
    margin-top: 0.1rem;
  }
  .done,
  .sw.done {
    background: color-mix(in srgb, var(--ok) 14%, transparent);
  }
  .skip,
  .sw.skip {
    background: color-mix(in srgb, #e0a020 22%, transparent);
  }
  .cur,
  .sw.cur {
    background: var(--accent-soft);
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .cur.warm,
  .sw.warm {
    background: color-mix(in srgb, #e0a020 25%, transparent);
    box-shadow: inset 0 0 0 2px #e0a020;
  }
  .cur.hot,
  .sw.hot {
    background: color-mix(in srgb, var(--bad) 18%, transparent);
    box-shadow: inset 0 0 0 2px var(--bad);
  }
  .ahead,
  .sw.ahead {
    background: var(--bg);
  }
  .open {
    background: var(--bg);
  }
  td.c.none {
    color: var(--muted, #aaa);
  }
  .cur-t {
    color: var(--accent);
    margin-right: 0.4rem;
  }
  .skip-t {
    color: #b07a00;
  }
  .pend {
    color: #b07a00;
    font-weight: 600;
  }
</style>
