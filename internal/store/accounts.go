package store

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Учётные записи игроков, вход по коду из письма, постоянные команды
// и участие учёток в играх. Правила (кто капитан, кто может удалить)
// — в httpapi; здесь только хранение.

var ErrExists = errors.New("store: уже существует")

type Account struct {
	ID        string
	Email     string
	Name      string
	CreatedAt time.Time
}

type LoginCode struct {
	Email     string
	CodeHash  string
	SentAt    time.Time
	ExpiresAt time.Time
	Attempts  int
}

type Crew struct {
	ID         string
	Name       string
	CaptainID  string
	InviteCode string
	CreatedAt  time.Time
	Members    []CrewMember // по времени вступления
}

type CrewMember struct {
	AccountID string
	Name      string
	JoinedAt  time.Time
}

// Entry — учётка играет игроком PlayerID команды TeamID в игре RunID.
type Entry struct {
	AccountID string
	RunID     string
	PlayerID  string
	TeamID    string
	Token     string
	CreatedAt time.Time
}

type AccountStore interface {
	PutLoginCode(ctx context.Context, c LoginCode) error
	GetLoginCode(ctx context.Context, email string) (LoginCode, error)
	BumpLoginAttempts(ctx context.Context, email string) error
	DeleteLoginCode(ctx context.Context, email string) error

	// EnsureAccount — учётка с этим адресом; создаётся при первом входе.
	EnsureAccount(ctx context.Context, email string) (Account, error)
	GetAccount(ctx context.Context, id string) (Account, error)
	SetAccountName(ctx context.Context, id, name string) error

	CreateSession(ctx context.Context, accountID, tokenHash string) error
	AccountBySession(ctx context.Context, tokenHash string) (Account, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	// CreateCrew — новая команда; капитан сразу в составе. ErrExists — занят инвайт.
	CreateCrew(ctx context.Context, name, captainID, invite string) (Crew, error)
	GetCrew(ctx context.Context, id string) (Crew, error)
	GetCrewByInvite(ctx context.Context, invite string) (Crew, error)
	ListCrews(ctx context.Context, accountID string) ([]Crew, error)
	RenameCrew(ctx context.Context, id, name string) error
	SetCrewInvite(ctx context.Context, id, invite string) error
	SetCrewCaptain(ctx context.Context, id, accountID string) error
	AddCrewMember(ctx context.Context, crewID, accountID string) error // повтор — не ошибка
	RemoveCrewMember(ctx context.Context, crewID, accountID string) error
	DeleteCrew(ctx context.Context, id string) error

	// AddEntry — запомнить, кем учётка играет; прежняя запись этой игры заменяется
	// (игрока могли удалить из команды, и он вступил заново).
	AddEntry(ctx context.Context, e Entry) error
	GetEntry(ctx context.Context, accountID, runID string) (Entry, error)
	// ListEntries — игры учётки (без корзины), новые сверху.
	ListEntries(ctx context.Context, accountID string) ([]Entry, error)
	LinkRunCrew(ctx context.Context, runID, teamID, crewID string) error
	// RunCrews — команда игры → постоянная команда.
	RunCrews(ctx context.Context, runID string) (map[string]string, error)
}

// --- Memory ---

type memAccounts struct {
	codes    map[string]LoginCode
	accounts map[string]Account
	byEmail  map[string]string
	sessions map[string]string
	crews    map[string]Crew // Members не заполнен — см. members
	members  map[string][]CrewMember
	entries  map[string]Entry // account/run
	runCrews map[string]map[string]string
}

func newMemAccounts() memAccounts {
	return memAccounts{
		codes: map[string]LoginCode{}, accounts: map[string]Account{}, byEmail: map[string]string{},
		sessions: map[string]string{}, crews: map[string]Crew{}, members: map[string][]CrewMember{},
		entries: map[string]Entry{}, runCrews: map[string]map[string]string{},
	}
}

func (m *Memory) PutLoginCode(_ context.Context, c LoginCode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acc.codes[c.Email] = c
	return nil
}

func (m *Memory) GetLoginCode(_ context.Context, email string) (LoginCode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.acc.codes[email]
	if !ok {
		return c, ErrNotFound
	}
	return c, nil
}

func (m *Memory) BumpLoginAttempts(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.acc.codes[email]; ok {
		c.Attempts++
		m.acc.codes[email] = c
	}
	return nil
}

func (m *Memory) DeleteLoginCode(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.acc.codes, email)
	return nil
}

func (m *Memory) EnsureAccount(_ context.Context, email string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.acc.byEmail[email]; ok {
		return m.acc.accounts[id], nil
	}
	a := Account{ID: newID(), Email: email, CreatedAt: time.Now().UTC()}
	m.acc.accounts[a.ID] = a
	m.acc.byEmail[email] = a.ID
	return a, nil
}

func (m *Memory) GetAccount(_ context.Context, id string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.acc.accounts[id]
	if !ok {
		return a, ErrNotFound
	}
	return a, nil
}

func (m *Memory) SetAccountName(_ context.Context, id, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.acc.accounts[id]
	if !ok {
		return ErrNotFound
	}
	a.Name = name
	m.acc.accounts[id] = a
	return nil
}

func (m *Memory) CreateSession(_ context.Context, accountID, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.acc.accounts[accountID]; !ok {
		return ErrNotFound
	}
	m.acc.sessions[tokenHash] = accountID
	return nil
}

func (m *Memory) AccountBySession(_ context.Context, tokenHash string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.acc.sessions[tokenHash]
	if !ok {
		return Account{}, ErrNotFound
	}
	return m.acc.accounts[id], nil
}

func (m *Memory) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.acc.sessions, tokenHash)
	return nil
}

func (m *Memory) crewView(c Crew) Crew {
	c.Members = nil
	for _, mb := range m.acc.members[c.ID] {
		mb.Name = m.acc.accounts[mb.AccountID].Name
		c.Members = append(c.Members, mb)
	}
	return c
}

func (m *Memory) CreateCrew(_ context.Context, name, captainID, invite string) (Crew, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.acc.accounts[captainID]; !ok {
		return Crew{}, ErrNotFound
	}
	for _, c := range m.acc.crews {
		if c.InviteCode == invite {
			return Crew{}, ErrExists
		}
	}
	now := time.Now().UTC()
	c := Crew{ID: newID(), Name: name, CaptainID: captainID, InviteCode: invite, CreatedAt: now}
	m.acc.crews[c.ID] = c
	m.acc.members[c.ID] = []CrewMember{{AccountID: captainID, JoinedAt: now}}
	return m.crewView(c), nil
}

func (m *Memory) GetCrew(_ context.Context, id string) (Crew, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.acc.crews[id]
	if !ok {
		return c, ErrNotFound
	}
	return m.crewView(c), nil
}

func (m *Memory) GetCrewByInvite(_ context.Context, invite string) (Crew, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.acc.crews {
		if c.InviteCode == invite {
			return m.crewView(c), nil
		}
	}
	return Crew{}, ErrNotFound
}

func (m *Memory) ListCrews(_ context.Context, accountID string) ([]Crew, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Crew
	for id, ms := range m.acc.members {
		if slices.ContainsFunc(ms, func(x CrewMember) bool { return x.AccountID == accountID }) {
			out = append(out, m.crewView(m.acc.crews[id]))
		}
	}
	slices.SortFunc(out, func(a, b Crew) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

func (m *Memory) updateCrew(id string, f func(*Crew)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.acc.crews[id]
	if !ok {
		return ErrNotFound
	}
	f(&c)
	m.acc.crews[id] = c
	return nil
}

func (m *Memory) RenameCrew(_ context.Context, id, name string) error {
	return m.updateCrew(id, func(c *Crew) { c.Name = name })
}

func (m *Memory) SetCrewInvite(_ context.Context, id, invite string) error {
	m.mu.Lock()
	for _, c := range m.acc.crews {
		if c.InviteCode == invite {
			m.mu.Unlock()
			return ErrExists
		}
	}
	m.mu.Unlock()
	return m.updateCrew(id, func(c *Crew) { c.InviteCode = invite })
}

func (m *Memory) SetCrewCaptain(_ context.Context, id, accountID string) error {
	return m.updateCrew(id, func(c *Crew) { c.CaptainID = accountID })
}

func (m *Memory) AddCrewMember(_ context.Context, crewID, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.acc.crews[crewID]; !ok {
		return ErrNotFound
	}
	if _, ok := m.acc.accounts[accountID]; !ok {
		return ErrNotFound
	}
	ms := m.acc.members[crewID]
	if !slices.ContainsFunc(ms, func(x CrewMember) bool { return x.AccountID == accountID }) {
		m.acc.members[crewID] = append(ms, CrewMember{AccountID: accountID, JoinedAt: time.Now().UTC()})
	}
	return nil
}

func (m *Memory) RemoveCrewMember(_ context.Context, crewID, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acc.members[crewID] = slices.DeleteFunc(m.acc.members[crewID], func(x CrewMember) bool { return x.AccountID == accountID })
	return nil
}

func (m *Memory) DeleteCrew(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.acc.crews, id)
	delete(m.acc.members, id)
	for _, rc := range m.acc.runCrews {
		for team, crew := range rc {
			if crew == id {
				delete(rc, team)
			}
		}
	}
	return nil
}

func (m *Memory) AddEntry(_ context.Context, e Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[e.RunID]; !ok {
		return ErrNotFound
	}
	k := e.AccountID + "/" + e.RunID
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	m.acc.entries[k] = e
	return nil
}

func (m *Memory) GetEntry(_ context.Context, accountID, runID string) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.acc.entries[accountID+"/"+runID]
	if !ok {
		return e, ErrNotFound
	}
	return e, nil
}

func (m *Memory) ListEntries(_ context.Context, accountID string) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for _, e := range m.acc.entries {
		if r, ok := m.runs[e.RunID]; e.AccountID == accountID && ok && r.DeletedAt == nil {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b Entry) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (m *Memory) LinkRunCrew(_ context.Context, runID, teamID, crewID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[runID]; !ok {
		return ErrNotFound
	}
	if m.acc.runCrews[runID] == nil {
		m.acc.runCrews[runID] = map[string]string{}
	}
	m.acc.runCrews[runID][teamID] = crewID
	return nil
}

func (m *Memory) RunCrews(_ context.Context, runID string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for k, v := range m.acc.runCrews[runID] {
		out[k] = v
	}
	return out, nil
}

// purgeAccounts — часть PurgeRun (под m.mu).
func (m *Memory) purgeAccounts(runID string) {
	for k, e := range m.acc.entries {
		if e.RunID == runID {
			delete(m.acc.entries, k)
		}
	}
	delete(m.acc.runCrews, runID)
}

// --- Postgres ---

func (p *Postgres) PutLoginCode(ctx context.Context, c LoginCode) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO login_codes (email, code_hash, sent_at, expires_at, attempts) VALUES ($1, $2, $3, $4, 0)
		ON CONFLICT (email) DO UPDATE SET code_hash = EXCLUDED.code_hash, sent_at = EXCLUDED.sent_at,
			expires_at = EXCLUDED.expires_at, attempts = 0`,
		c.Email, c.CodeHash, c.SentAt, c.ExpiresAt)
	return err
}

func (p *Postgres) GetLoginCode(ctx context.Context, email string) (LoginCode, error) {
	c := LoginCode{Email: email}
	err := p.pool.QueryRow(ctx, `SELECT code_hash, sent_at, expires_at, attempts FROM login_codes WHERE email = $1`, email).
		Scan(&c.CodeHash, &c.SentAt, &c.ExpiresAt, &c.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (p *Postgres) BumpLoginAttempts(ctx context.Context, email string) error {
	_, err := p.pool.Exec(ctx, `UPDATE login_codes SET attempts = attempts + 1 WHERE email = $1`, email)
	return err
}

func (p *Postgres) DeleteLoginCode(ctx context.Context, email string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM login_codes WHERE email = $1`, email)
	return err
}

func (p *Postgres) EnsureAccount(ctx context.Context, email string) (Account, error) {
	var a Account
	err := p.pool.QueryRow(ctx, `
		INSERT INTO accounts (id, email) VALUES ($1, $2)
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING id, email, name, created_at`, newID(), email).
		Scan(&a.ID, &a.Email, &a.Name, &a.CreatedAt)
	return a, err
}

func (p *Postgres) GetAccount(ctx context.Context, id string) (Account, error) {
	var a Account
	err := p.pool.QueryRow(ctx, `SELECT id, email, name, created_at FROM accounts WHERE id = $1`, id).
		Scan(&a.ID, &a.Email, &a.Name, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (p *Postgres) exec1(ctx context.Context, sql string, args ...any) error {
	tag, err := p.pool.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) SetAccountName(ctx context.Context, id, name string) error {
	return p.exec1(ctx, `UPDATE accounts SET name = $2 WHERE id = $1`, id, name)
}

func (p *Postgres) CreateSession(ctx context.Context, accountID, tokenHash string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO account_sessions (token_hash, account_id) VALUES ($1, $2)`, tokenHash, accountID)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) AccountBySession(ctx context.Context, tokenHash string) (Account, error) {
	var a Account
	err := p.pool.QueryRow(ctx, `
		WITH s AS (UPDATE account_sessions SET last_seen_at = now() WHERE token_hash = $1 RETURNING account_id)
		SELECT a.id, a.email, a.name, a.created_at FROM accounts a JOIN s ON s.account_id = a.id`, tokenHash).
		Scan(&a.ID, &a.Email, &a.Name, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (p *Postgres) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM account_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (p *Postgres) CreateCrew(ctx context.Context, name, captainID, invite string) (Crew, error) {
	id := newID()
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO crews (id, name, captain_id, invite_code) VALUES ($1, $2, $3, $4)`,
			id, name, captainID, invite); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO crew_members (crew_id, account_id) VALUES ($1, $2)`, id, captainID)
		return err
	})
	switch {
	case isUniqueViolation(err):
		return Crew{}, ErrExists
	case isForeignKeyViolation(err):
		return Crew{}, ErrNotFound
	case err != nil:
		return Crew{}, err
	}
	return p.GetCrew(ctx, id)
}

func (p *Postgres) crews(ctx context.Context, where string, arg any) ([]Crew, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT c.id, c.name, c.captain_id, c.invite_code, c.created_at, m.account_id, a.name, m.joined_at
		FROM crews c
		JOIN crew_members m ON m.crew_id = c.id
		JOIN accounts a ON a.id = m.account_id
		WHERE `+where+`
		ORDER BY c.name, c.id, m.joined_at, m.account_id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Crew
	for rows.Next() {
		var c Crew
		var mb CrewMember
		if err := rows.Scan(&c.ID, &c.Name, &c.CaptainID, &c.InviteCode, &c.CreatedAt, &mb.AccountID, &mb.Name, &mb.JoinedAt); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].ID == c.ID {
			out[n-1].Members = append(out[n-1].Members, mb)
			continue
		}
		c.Members = []CrewMember{mb}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *Postgres) crew(ctx context.Context, where string, arg any) (Crew, error) {
	cs, err := p.crews(ctx, where, arg)
	if err != nil {
		return Crew{}, err
	}
	if len(cs) == 0 {
		return Crew{}, ErrNotFound
	}
	return cs[0], nil
}

func (p *Postgres) GetCrew(ctx context.Context, id string) (Crew, error) {
	return p.crew(ctx, `c.id = $1`, id)
}

func (p *Postgres) GetCrewByInvite(ctx context.Context, invite string) (Crew, error) {
	return p.crew(ctx, `c.invite_code = $1`, invite)
}

func (p *Postgres) ListCrews(ctx context.Context, accountID string) ([]Crew, error) {
	return p.crews(ctx, `c.id IN (SELECT crew_id FROM crew_members WHERE account_id = $1)`, accountID)
}

func (p *Postgres) RenameCrew(ctx context.Context, id, name string) error {
	return p.exec1(ctx, `UPDATE crews SET name = $2 WHERE id = $1`, id, name)
}

func (p *Postgres) SetCrewInvite(ctx context.Context, id, invite string) error {
	err := p.exec1(ctx, `UPDATE crews SET invite_code = $2 WHERE id = $1`, id, invite)
	if isUniqueViolation(err) {
		return ErrExists
	}
	return err
}

func (p *Postgres) SetCrewCaptain(ctx context.Context, id, accountID string) error {
	return p.exec1(ctx, `UPDATE crews SET captain_id = $2 WHERE id = $1`, id, accountID)
}

func (p *Postgres) AddCrewMember(ctx context.Context, crewID, accountID string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO crew_members (crew_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, crewID, accountID)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) RemoveCrewMember(ctx context.Context, crewID, accountID string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM crew_members WHERE crew_id = $1 AND account_id = $2`, crewID, accountID)
	return err
}

func (p *Postgres) DeleteCrew(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM crews WHERE id = $1`, id)
	return err
}

func (p *Postgres) AddEntry(ctx context.Context, e Entry) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO account_entries (account_id, run_id, player_id, team_id, token) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (account_id, run_id) DO UPDATE SET player_id = EXCLUDED.player_id,
			team_id = EXCLUDED.team_id, token = EXCLUDED.token, created_at = now()`,
		e.AccountID, e.RunID, e.PlayerID, e.TeamID, e.Token)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func scanEntries(rows pgx.Rows) ([]Entry, error) {
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.AccountID, &e.RunID, &e.PlayerID, &e.TeamID, &e.Token, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (p *Postgres) GetEntry(ctx context.Context, accountID, runID string) (Entry, error) {
	rows, err := p.pool.Query(ctx, `SELECT account_id, run_id, player_id, team_id, token, created_at
		FROM account_entries WHERE account_id = $1 AND run_id = $2`, accountID, runID)
	if err != nil {
		return Entry{}, err
	}
	es, err := scanEntries(rows)
	if err != nil {
		return Entry{}, err
	}
	if len(es) == 0 {
		return Entry{}, ErrNotFound
	}
	return es[0], nil
}

func (p *Postgres) ListEntries(ctx context.Context, accountID string) ([]Entry, error) {
	rows, err := p.pool.Query(ctx, `SELECT e.account_id, e.run_id, e.player_id, e.team_id, e.token, e.created_at
		FROM account_entries e JOIN runs r ON r.id = e.run_id
		WHERE e.account_id = $1 AND r.deleted_at IS NULL ORDER BY e.created_at DESC`, accountID)
	if err != nil {
		return nil, err
	}
	return scanEntries(rows)
}

func (p *Postgres) LinkRunCrew(ctx context.Context, runID, teamID, crewID string) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO run_crews (run_id, team_id, crew_id) VALUES ($1, $2, $3)
		ON CONFLICT (run_id, team_id) DO UPDATE SET crew_id = EXCLUDED.crew_id`, runID, teamID, crewID)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) RunCrews(ctx context.Context, runID string) (map[string]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT team_id, crew_id FROM run_crews WHERE run_id = $1`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var t, c string
		if err := rows.Scan(&t, &c); err != nil {
			return nil, err
		}
		out[t] = c
	}
	return out, rows.Err()
}
