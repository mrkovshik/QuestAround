package httpapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"questaround/internal/core"
	qmail "questaround/internal/mail"
	"questaround/internal/scenario"
	"questaround/internal/store"
)

// Учётные записи игроков. Вход — по коду из письма, без пароля: код же
// подтверждает адрес. Сессия — токен «a.<секрет>» в заголовке Authorization;
// в базе только sha256 секрета. Записаться на игру и вступить в команду на
// сайте можно только с учёткой (VK-бот работает без неё).

const (
	loginCodeTTL      = 15 * time.Minute
	loginResendAfter  = 60 * time.Second
	loginMaxAttempts  = 5
	loginCodesPerHour = 10 // с одного IP
	maxAccountName    = 40
	maxCrewName       = 40
	accountPrefix     = "a."
)

var (
	errNameRequired = newErr(http.StatusBadRequest, "name_required", "укажите имя в профиле")
	errNotCaptain   = newErr(http.StatusForbidden, "not_captain", "это может только капитан команды")
	errNotMember    = newErr(http.StatusForbidden, "not_member", "вы не в этой команде")
)

// --- вход ---

func normEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 || strings.ContainsAny(s, " <>\"") {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", false
	}
	at := strings.LastIndex(s, "@")
	if at < 1 || !strings.Contains(s[at+1:], ".") {
		return "", false
	}
	return s, true
}

func loginCodeHash(email, code string) string { return hashSecret(email + "\x00" + code) }

func newLoginCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// ipLimiter — не больше n событий в час с одного адреса.
type ipLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *ipLimiter) allow(ip string, n int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	cut := now.Add(-time.Hour)
	hs := slices.DeleteFunc(l.hits[ip], func(t time.Time) bool { return t.Before(cut) })
	if len(hs) >= n {
		l.hits[ip] = hs
		return false
	}
	l.hits[ip] = append(hs, now)
	if len(l.hits) > 10000 { // не копим мусор
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

// clientIP — адрес игрока; за Caddy — первый из X-Forwarded-For.
func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) sendLoginCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email   string `json:"email"`
		Consent bool   `json:"consent"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	email, ok := normEmail(req.Email)
	if !ok {
		s.writeError(w, r, newErr(http.StatusBadRequest, "bad_email", "проверьте адрес почты"))
		return
	}
	if !req.Consent {
		s.writeError(w, r, newErr(http.StatusBadRequest, "consent_required", "нужно согласие на обработку персональных данных"))
		return
	}
	now := s.now()
	ctx := r.Context()
	if prev, err := s.cfg.Store.GetLoginCode(ctx, email); err == nil && now.Sub(prev.SentAt) < loginResendAfter {
		wait := int((loginResendAfter - now.Sub(prev.SentAt)).Seconds()) + 1
		s.writeError(w, r, newErr(http.StatusTooManyRequests, "too_soon", fmt.Sprintf("код уже отправлен, повторить можно через %d с", wait)))
		return
	}
	if !s.loginIPs.allow(clientIP(r), loginCodesPerHour, now) {
		s.writeError(w, r, newErr(http.StatusTooManyRequests, "rate_limited", "слишком много запросов, попробуйте через час"))
		return
	}
	code := newLoginCode()
	if err := s.cfg.Store.PutLoginCode(ctx, store.LoginCode{
		Email: email, CodeHash: loginCodeHash(email, code), SentAt: now, ExpiresAt: now.Add(loginCodeTTL),
	}); err != nil {
		s.writeError(w, r, err)
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	err := s.mailer().Send(sctx, qmail.Message{
		To:      email,
		Subject: "Код для входа: " + code,
		Text: "Код для входа в QuestAround: " + code + "\n\n" +
			"Введите его на сайте. Код действует 15 минут.\n" +
			"Если вы не запрашивали код — просто удалите это письмо.\n",
	})
	if err != nil {
		s.log.Error("письмо с кодом не отправлено", "err", err)
		_ = s.cfg.Store.DeleteLoginCode(ctx, email)
		s.writeError(w, r, newErr(http.StatusBadGateway, "mail_failed", "не удалось отправить письмо, попробуйте позже"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"resend_after": int(loginResendAfter.Seconds())})
}

type accountDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func accountView(a store.Account) accountDTO {
	return accountDTO{ID: a.ID, Email: a.Email, Name: a.Name}
}

func (s *Server) verifyLoginCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	ctx := r.Context()
	email, _ := normEmail(req.Email)
	lc, err := s.cfg.Store.GetLoginCode(ctx, email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && s.now().After(lc.ExpiresAt)) {
		s.writeError(w, r, newErr(http.StatusBadRequest, "code_expired", "код устарел — запросите новый"))
		return
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if lc.Attempts >= loginMaxAttempts {
		_ = s.cfg.Store.DeleteLoginCode(ctx, email)
		s.writeError(w, r, newErr(http.StatusBadRequest, "code_expired", "слишком много попыток — запросите новый код"))
		return
	}
	code := strings.Join(strings.Fields(req.Code), "")
	if subtle.ConstantTimeCompare([]byte(loginCodeHash(email, code)), []byte(lc.CodeHash)) != 1 {
		_ = s.cfg.Store.BumpLoginAttempts(ctx, email)
		s.writeError(w, r, newErr(http.StatusBadRequest, "bad_code", "неверный код"))
		return
	}
	_ = s.cfg.Store.DeleteLoginCode(ctx, email)
	acc, err := s.cfg.Store.EnsureAccount(ctx, email)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	secret := newSecret()
	if err := s.cfg.Store.CreateSession(ctx, acc.ID, hashSecret(secret)); err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Token   string     `json:"token"`
		Account accountDTO `json:"account"`
	}{accountPrefix + secret, accountView(acc)})
}

// --- авторизация учёткой ---

type accountHandler func(w http.ResponseWriter, r *http.Request, a store.Account)

func (s *Server) accountAuth(h accountHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(bearer(r), accountPrefix)
		if !ok || tok == "" {
			s.writeError(w, r, errUnauthorized)
			return
		}
		a, err := s.cfg.Store.AccountBySession(r.Context(), hashSecret(tok))
		if errors.Is(err, store.ErrNotFound) {
			s.writeError(w, r, errUnauthorized)
			return
		}
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		h(w, r, a)
	})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ store.Account) {
	tok, _ := strings.CutPrefix(bearer(r), accountPrefix)
	_ = s.cfg.Store.DeleteSession(r.Context(), hashSecret(tok))
	w.WriteHeader(http.StatusNoContent)
}

func cleanName(s string, max int) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	return s, s != "" && utf8.RuneCountInString(s) <= max
}

// --- профиль ---

type crewMemberDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Captain bool   `json:"captain,omitempty"`
}

type crewDTO struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Captain bool            `json:"captain"` // я — капитан
	Invite  string          `json:"invite,omitempty"`
	Members []crewMemberDTO `json:"members"`
}

func crewView(c store.Crew, me string) crewDTO {
	d := crewDTO{ID: c.ID, Name: c.Name, Captain: c.CaptainID == me, Members: []crewMemberDTO{}}
	if d.Captain || isMember(c, me) {
		d.Invite = c.InviteCode // пригласить может любой из состава
	}
	for _, m := range c.Members {
		d.Members = append(d.Members, crewMemberDTO{ID: m.AccountID, Name: m.Name, Captain: m.AccountID == c.CaptainID})
	}
	return d
}

func isMember(c store.Crew, accountID string) bool {
	return slices.ContainsFunc(c.Members, func(m store.CrewMember) bool { return m.AccountID == accountID })
}

type myGameDTO struct {
	Code     string     `json:"code"`
	Title    string     `json:"title"`
	Status   string     `json:"status"`
	StartsAt *time.Time `json:"starts_at,omitempty"`
	City     string     `json:"city,omitempty"`
	Team     string     `json:"team"`
	Token    string     `json:"token"`
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, a store.Account) {
	ctx := r.Context()
	crews, err := s.cfg.Store.ListCrews(ctx, a.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	entries, err := s.cfg.Store.ListEntries(ctx, a.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	out := struct {
		Account accountDTO  `json:"account"`
		Crews   []crewDTO   `json:"crews"`
		Games   []myGameDTO `json:"games"`
	}{accountView(a), []crewDTO{}, []myGameDTO{}}
	for _, c := range crews {
		out.Crews = append(out.Crews, crewView(c, a.ID))
	}
	for _, e := range entries {
		run, err := s.cfg.Store.GetRun(ctx, e.RunID)
		if err != nil {
			continue
		}
		rn, err := s.cfg.Runners.Get(ctx, e.RunID)
		if err != nil {
			continue
		}
		d := myGameDTO{Code: run.PublicCode, Token: e.Token}
		gone := false
		_ = rn.Read(ctx, func(g *core.Game) {
			if p := g.Players[e.PlayerID]; p == nil || p.Removed {
				gone = true
				return
			}
			d.Title, d.Status = runTitle(run, g), string(g.Status)
			d.StartsAt, d.City = g.Listing.StartsAt, g.Listing.City
			if t := g.Teams[e.TeamID]; t != nil {
				d.Team = t.Name
			}
		})
		if !gone {
			out.Games = append(out.Games, d)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	name, ok := cleanName(req.Name, maxAccountName)
	if !ok {
		s.writeError(w, r, newErr(http.StatusBadRequest, "bad_name", fmt.Sprintf("имя — от 1 до %d символов", maxAccountName)))
		return
	}
	if err := s.cfg.Store.SetAccountName(r.Context(), a.ID, name); err != nil {
		s.writeError(w, r, err)
		return
	}
	a.Name = name
	writeJSON(w, http.StatusOK, accountView(a))
}

// --- постоянные команды ---

func (s *Server) newCrew(ctx context.Context, name, captainID string) (store.Crew, error) {
	for range 5 {
		c, err := s.cfg.Store.CreateCrew(ctx, name, captainID, newInviteCode())
		if !errors.Is(err, store.ErrExists) {
			return c, err
		}
	}
	return store.Crew{}, errors.New("не удалось подобрать код приглашения")
}

func (s *Server) createCrew(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	name, ok := cleanName(req.Name, maxCrewName)
	if !ok {
		s.writeError(w, r, newErr(http.StatusBadRequest, "bad_name", fmt.Sprintf("название — от 1 до %d символов", maxCrewName)))
		return
	}
	c, err := s.newCrew(r.Context(), name, a.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, crewView(c, a.ID))
}

// myCrew — команда из пути; captain — требовать капитана.
func (s *Server) myCrew(r *http.Request, a store.Account, captain bool) (store.Crew, error) {
	c, err := s.cfg.Store.GetCrew(r.Context(), r.PathValue("crew"))
	if err != nil {
		return c, err
	}
	if !isMember(c, a.ID) {
		return c, errNotMember
	}
	if captain && c.CaptainID != a.ID {
		return c, errNotCaptain
	}
	return c, nil
}

func (s *Server) crewResult(w http.ResponseWriter, r *http.Request, id string, a store.Account) {
	c, err := s.cfg.Store.GetCrew(r.Context(), id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, crewView(c, a.ID))
}

func (s *Server) renameCrew(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	c, err := s.myCrew(r, a, true)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	name, ok := cleanName(req.Name, maxCrewName)
	if !ok {
		s.writeError(w, r, newErr(http.StatusBadRequest, "bad_name", fmt.Sprintf("название — от 1 до %d символов", maxCrewName)))
		return
	}
	if err := s.cfg.Store.RenameCrew(r.Context(), c.ID, name); err != nil {
		s.writeError(w, r, err)
		return
	}
	s.crewResult(w, r, c.ID, a)
}

func (s *Server) rotateCrewInvite(w http.ResponseWriter, r *http.Request, a store.Account) {
	c, err := s.myCrew(r, a, true)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	for range 5 {
		if err = s.cfg.Store.SetCrewInvite(r.Context(), c.ID, newInviteCode()); !errors.Is(err, store.ErrExists) {
			break
		}
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	s.crewResult(w, r, c.ID, a)
}

func (s *Server) setCrewCaptain(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		AccountID string `json:"account_id"`
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	c, err := s.myCrew(r, a, true)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if !isMember(c, req.AccountID) {
		s.writeError(w, r, newErr(http.StatusBadRequest, "not_member", "этого игрока нет в команде"))
		return
	}
	if err := s.cfg.Store.SetCrewCaptain(r.Context(), c.ID, req.AccountID); err != nil {
		s.writeError(w, r, err)
		return
	}
	s.crewResult(w, r, c.ID, a)
}

// removeCrewMember — капитан удаляет игрока или игрок выходит сам. Ушёл капитан —
// капитаном становится самый давний участник; ушёл последний — команда удаляется.
func (s *Server) removeCrewMember(w http.ResponseWriter, r *http.Request, a store.Account) {
	target := r.PathValue("account")
	c, err := s.myCrew(r, a, target != a.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ctx := r.Context()
	if !isMember(c, target) {
		s.writeError(w, r, store.ErrNotFound)
		return
	}
	if err := s.cfg.Store.RemoveCrewMember(ctx, c.ID, target); err != nil {
		s.writeError(w, r, err)
		return
	}
	rest := slices.DeleteFunc(slices.Clone(c.Members), func(m store.CrewMember) bool { return m.AccountID == target })
	if len(rest) == 0 {
		if err := s.cfg.Store.DeleteCrew(ctx, c.ID); err != nil {
			s.writeError(w, r, err)
			return
		}
	} else if c.CaptainID == target {
		if err := s.cfg.Store.SetCrewCaptain(ctx, c.ID, rest[0].AccountID); err != nil {
			s.writeError(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) crewInviteInfo(w http.ResponseWriter, r *http.Request) {
	c, err := s.cfg.Store.GetCrewByInvite(r.Context(), strings.ToUpper(r.PathValue("invite")))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	d := struct {
		Name    string   `json:"name"`
		Members []string `json:"members"`
	}{Name: c.Name, Members: []string{}}
	for _, m := range c.Members {
		d.Members = append(d.Members, m.Name)
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) joinCrew(w http.ResponseWriter, r *http.Request, a store.Account) {
	c, err := s.cfg.Store.GetCrewByInvite(r.Context(), strings.ToUpper(r.PathValue("invite")))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if err := s.cfg.Store.AddCrewMember(r.Context(), c.ID, a.ID); err != nil {
		s.writeError(w, r, err)
		return
	}
	s.crewResult(w, r, c.ID, a)
}

// --- запись на игру ---

type myTeamDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	CrewID   string `json:"crew_id"`
	Players  int    `json:"players"`
	Joinable bool   `json:"joinable"`
}

// gameMe — что учётка может сделать в игре: уже играет (credentials), её
// постоянные команды, которые уже записаны (вступить кнопкой), и те, что ещё нет.
func (s *Server) gameMe(w http.ResponseWriter, r *http.Request, a store.Account) {
	ctx := r.Context()
	run, rn, err := s.runByCode(ctx, r.PathValue("code"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	crews, err := s.cfg.Store.ListCrews(ctx, a.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	links, err := s.cfg.Store.RunCrews(ctx, run.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	entry, entryErr := s.cfg.Store.GetEntry(ctx, a.ID, run.ID)
	out := struct {
		Joined    *credentialsDTO `json:"joined"`
		MyTeams   []myTeamDTO     `json:"my_teams"`   // мои постоянные команды, уже записанные
		FreeCrews []crewDTO       `json:"free_crews"` // мои команды, которые можно записать (я капитан)
	}{MyTeams: []myTeamDTO{}, FreeCrews: []crewDTO{}}
	_ = rn.Read(ctx, func(g *core.Game) {
		if entryErr == nil {
			if p := g.Players[entry.PlayerID]; p != nil && !p.Removed {
				out.Joined = &credentialsDTO{Token: entry.Token, PlayerID: entry.PlayerID, TeamID: p.TeamID}
			}
		}
		maxSize := g.Scenario.Participants.TeamSize.Max
		registered := map[string]bool{}
		for teamID, crewID := range links {
			t := g.Teams[teamID]
			if t == nil || t.Status == core.TeamStatusWithdrawn {
				continue
			}
			registered[crewID] = true
			idx := slices.IndexFunc(crews, func(c store.Crew) bool { return c.ID == crewID })
			if idx < 0 {
				continue
			}
			n := len(g.ActivePlayers(t.ID))
			out.MyTeams = append(out.MyTeams, myTeamDTO{
				ID: t.ID, Name: t.Name, CrewID: crewID, Players: n,
				Joinable: t.Status != core.TeamStatusFinished && g.Status != core.RunStatusFinished && (maxSize == 0 || n < maxSize),
			})
		}
		for _, c := range crews {
			if c.CaptainID == a.ID && !registered[c.ID] {
				out.FreeCrews = append(out.FreeCrews, crewView(c, a.ID))
			}
		}
	})
	slices.SortFunc(out.MyTeams, func(x, y myTeamDTO) int { return strings.Compare(x.Name, y.Name) })
	writeJSON(w, http.StatusOK, out)
}

// alreadyIn — учётка уже играет в этой игре (и игрок не удалён).
func (s *Server) alreadyIn(ctx context.Context, a store.Account, runID string, g func(func(*core.Game)) error) (*credentialsDTO, error) {
	e, err := s.cfg.Store.GetEntry(ctx, a.ID, runID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out *credentialsDTO
	err = g(func(game *core.Game) {
		if p := game.Players[e.PlayerID]; p != nil && !p.Removed {
			out = &credentialsDTO{Token: e.Token, PlayerID: e.PlayerID, TeamID: p.TeamID}
		}
	})
	return out, err
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		CrewID   string `json:"crew_id"`   // записать постоянную команду
		TeamName string `json:"team_name"` // или новую — она станет постоянной
		Contact  string `json:"contact"`   // телефон или Telegram для ведущего; пусто — почта
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	if a.Name == "" {
		s.writeError(w, r, errNameRequired)
		return
	}
	ctx := r.Context()
	run, rn, err := s.runByCode(ctx, r.PathValue("code"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	read := func(f func(*core.Game)) error { return rn.Read(ctx, f) }
	if cred, err := s.alreadyIn(ctx, a, run.ID, read); err != nil || cred != nil {
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, cred)
		return
	}
	var solo bool
	_ = read(func(g *core.Game) { solo = g.Scenario.Participants.Mode == scenario.ParticipantsSolo })

	var crew *store.Crew
	name := a.Name // одиночная игра: команда из одного, с именем игрока
	if !solo {
		if req.CrewID != "" {
			c, err := s.cfg.Store.GetCrew(ctx, req.CrewID)
			if err != nil {
				s.writeError(w, r, err)
				return
			}
			if c.CaptainID != a.ID {
				s.writeError(w, r, errNotCaptain)
				return
			}
			links, err := s.cfg.Store.RunCrews(ctx, run.ID)
			if err != nil {
				s.writeError(w, r, err)
				return
			}
			taken := false
			_ = read(func(g *core.Game) {
				for teamID, crewID := range links {
					if t := g.Teams[teamID]; crewID == c.ID && t != nil && t.Status != core.TeamStatusWithdrawn {
						taken = true
					}
				}
			})
			if taken {
				s.writeError(w, r, newErr(http.StatusConflict, "crew_registered", "эта команда уже записана на игру"))
				return
			}
			crew, name = &c, c.Name
		} else {
			n, ok := cleanName(req.TeamName, maxCrewName)
			if !ok {
				s.writeError(w, r, newErr(http.StatusBadRequest, "bad_name", fmt.Sprintf("название команды — от 1 до %d символов", maxCrewName)))
				return
			}
			name = n
		}
	}

	secret := newSecret()
	cmd := core.RegisterTeam{
		TeamID: newID(), Name: name, Contact: cmp.Or(strings.TrimSpace(req.Contact), a.Email),
		Captain: &core.NewPlayer{ID: newID(), Name: a.Name, TokenHash: hashSecret(secret)},
	}
	for range 5 { // повтор на редкой коллизии инвайт-кода
		cmd.InviteCode = newInviteCode()
		_, err = rn.Do(ctx, cmd)
		if !errors.Is(err, core.ErrInviteTaken) {
			break
		}
	}
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	// Новая команда становится постоянной — уже после записи на игру,
	// чтобы отказ (регистрация закрыта) не плодил пустые команды.
	if !solo && crew == nil {
		c, err := s.newCrew(ctx, name, a.ID)
		if err != nil {
			s.log.Error("постоянная команда не создана", "err", err)
		} else {
			crew = &c
		}
	}
	if crew != nil {
		if err := s.cfg.Store.LinkRunCrew(ctx, run.ID, cmd.TeamID, crew.ID); err != nil {
			s.log.Error("связь с постоянной командой не сохранена", "err", err)
		}
	}
	cred := credentialsDTO{
		Token: makeToken(run.ID, cmd.Captain.ID, secret), PlayerID: cmd.Captain.ID,
		TeamID: cmd.TeamID, InviteCode: cmd.InviteCode,
	}
	s.saveEntry(ctx, a, run.ID, cred)
	writeJSON(w, http.StatusCreated, cred)
}

func (s *Server) saveEntry(ctx context.Context, a store.Account, runID string, c credentialsDTO) {
	err := s.cfg.Store.AddEntry(ctx, store.Entry{AccountID: a.ID, RunID: runID, PlayerID: c.PlayerID, TeamID: c.TeamID, Token: c.Token})
	if err != nil {
		s.log.Error("участие учётки в игре не сохранено", "err", err)
	}
}

func (s *Server) joinTeam(w http.ResponseWriter, r *http.Request, a store.Account) {
	var req struct {
		TeamID     string `json:"team_id"`     // команда моей постоянной команды
		InviteCode string `json:"invite_code"` // или по приглашению капитана
	}
	if err := readJSON(w, r, &req); err != nil {
		s.writeError(w, r, err)
		return
	}
	if a.Name == "" {
		s.writeError(w, r, errNameRequired)
		return
	}
	ctx := r.Context()
	run, rn, err := s.runByCode(ctx, r.PathValue("code"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	read := func(f func(*core.Game)) error { return rn.Read(ctx, f) }
	if cred, err := s.alreadyIn(ctx, a, run.ID, read); err != nil || cred != nil {
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, cred)
		return
	}
	links, err := s.cfg.Store.RunCrews(ctx, run.ID)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	invite := strings.ToUpper(strings.TrimSpace(req.InviteCode))
	if req.TeamID != "" {
		crewID, ok := links[req.TeamID]
		if !ok {
			s.writeError(w, r, errNotMember)
			return
		}
		c, err := s.cfg.Store.GetCrew(ctx, crewID)
		if err != nil || !isMember(c, a.ID) {
			s.writeError(w, r, errNotMember)
			return
		}
		_ = read(func(g *core.Game) {
			if t := g.Teams[req.TeamID]; t != nil {
				invite = t.InviteCode
			}
		})
	}
	secret := newSecret()
	np := core.NewPlayer{ID: newID(), Name: a.Name, TokenHash: hashSecret(secret)}
	out, err := rn.Do(ctx, core.JoinTeam{InviteCode: invite, Player: np})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	teamID := out.Events[0].TeamID
	// Вступил по приглашению в команду с постоянным составом — теперь и в нём.
	if crewID, ok := links[teamID]; ok {
		if err := s.cfg.Store.AddCrewMember(ctx, crewID, a.ID); err != nil {
			s.log.Error("игрок не добавлен в постоянную команду", "err", err)
		}
	}
	cred := credentialsDTO{Token: makeToken(run.ID, np.ID, secret), PlayerID: np.ID, TeamID: teamID}
	s.saveEntry(ctx, a, run.ID, cred)
	writeJSON(w, http.StatusCreated, cred)
}

func (s *Server) mailer() qmail.Sender {
	if s.cfg.Mail != nil {
		return s.cfg.Mail
	}
	return qmail.Log{Logger: s.log}
}
