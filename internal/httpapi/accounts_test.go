package httpapi

import (
	"context"
	"regexp"
	"sync"
	"testing"

	qmail "questaround/internal/mail"
)

type captureMail struct {
	mu   sync.Mutex
	sent []qmail.Message
}

func (c *captureMail) Send(_ context.Context, m qmail.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, m)
	return nil
}

func (c *captureMail) lastCode(t *testing.T) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.sent) == 0 {
		t.Fatal("писем нет")
	}
	m := regexp.MustCompile(`\d{6}`).FindString(c.sent[len(c.sent)-1].Text)
	if m == "" {
		t.Fatalf("в письме нет кода: %q", c.sent[len(c.sent)-1].Text)
	}
	return m
}

type meDTO struct {
	Account accountDTO  `json:"account"`
	Crews   []crewDTO   `json:"crews"`
	Games   []myGameDTO `json:"games"`
}

type gameMeDTO struct {
	Joined    *credentialsDTO `json:"joined"`
	MyTeams   []myTeamDTO     `json:"my_teams"`
	FreeCrews []crewDTO       `json:"free_crews"`
}

func TestLoginByCode(t *testing.T) {
	ts := newTestServer(t)
	mc := &captureMail{}
	ts.api.cfg.Mail = mc

	ts.must(400, "POST", "/api/v1/auth/code", "", map[string]any{"email": "не почта", "consent": true})
	if c := ts.must(400, "POST", "/api/v1/auth/code", "", map[string]any{"email": "a@b.ru"}).errCode(t); c != "consent_required" {
		t.Fatal(c)
	}
	ts.must(200, "POST", "/api/v1/auth/code", "", map[string]any{"email": " Anya@Example.COM ", "consent": true})
	code := mc.lastCode(t)
	if c := ts.must(429, "POST", "/api/v1/auth/code", "", map[string]any{"email": "anya@example.com", "consent": true}).errCode(t); c != "too_soon" {
		t.Fatalf("повтор сразу: %s", c)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if c := ts.must(400, "POST", "/api/v1/auth/verify", "", map[string]string{"email": "anya@example.com", "code": wrong}).errCode(t); c != "bad_code" {
		t.Fatal(c)
	}
	var v struct {
		Token   string     `json:"token"`
		Account accountDTO `json:"account"`
	}
	ts.must(200, "POST", "/api/v1/auth/verify", "", map[string]string{"email": "ANYA@example.com", "code": code[:3] + " " + code[3:]}).json(t, &v)
	if v.Account.Email != "anya@example.com" || v.Account.Name != "" {
		t.Fatalf("учётка: %+v", v.Account)
	}
	// Код одноразовый.
	if c := ts.must(400, "POST", "/api/v1/auth/verify", "", map[string]string{"email": "anya@example.com", "code": code}).errCode(t); c != "code_expired" {
		t.Fatal(c)
	}

	var me meDTO
	ts.must(200, "GET", "/api/v1/me", v.Token, nil).json(t, &me)
	if me.Account.ID != v.Account.ID || len(me.Crews) != 0 || len(me.Games) != 0 {
		t.Fatalf("профиль: %+v", me)
	}
	ts.must(400, "PATCH", "/api/v1/me", v.Token, map[string]string{"name": "  "})
	ts.must(200, "PATCH", "/api/v1/me", v.Token, map[string]string{"name": " Аня  К "})
	ts.must(200, "GET", "/api/v1/me", v.Token, nil).json(t, &me)
	if me.Account.Name != "Аня К" {
		t.Fatalf("имя: %q", me.Account.Name)
	}
	ts.must(401, "GET", "/api/v1/me", "a.чужой", nil)
	ts.must(401, "GET", "/api/v1/me", "", nil)
	ts.must(204, "POST", "/api/v1/auth/logout", v.Token, nil)
	ts.must(401, "GET", "/api/v1/me", v.Token, nil)

	// Перебор: после пяти ошибок код сгорает.
	ts.api.cfg.Store.DeleteLoginCode(context.Background(), "boris@example.com")
	ts.must(200, "POST", "/api/v1/auth/code", "", map[string]any{"email": "boris@example.com", "consent": true})
	code = mc.lastCode(t)
	for range loginMaxAttempts {
		ts.must(400, "POST", "/api/v1/auth/verify", "", map[string]string{"email": "boris@example.com", "code": "x"})
	}
	ts.must(400, "POST", "/api/v1/auth/verify", "", map[string]string{"email": "boris@example.com", "code": code})
}

func TestCrewsAndGameRegistration(t *testing.T) {
	ts := newTestServer(t)
	var sv scenarioVersionDTO
	ts.must(201, "POST", "/admin/v1/scenarios", adminToken, slivYAML).json(t, &sv)
	var run runDTO
	ts.must(201, "POST", "/admin/v1/runs", adminToken, map[string]string{"scenario_version_id": sv.ID}).json(t, &run)
	game := "/api/v1/games/" + run.PublicCode

	anya, boris, vera := ts.account("Аня"), ts.account("Борис"), ts.account("Вера")

	// Без учётки записаться нельзя; без имени — тоже.
	ts.must(401, "POST", game+"/teams", "", map[string]string{"team_name": "Ёжики"})
	noName := ts.account("x")
	ts.api.cfg.Store.SetAccountName(context.Background(), mustAccount(t, ts, noName).ID, "")
	if c := ts.must(400, "POST", game+"/teams", noName, map[string]string{"team_name": "Ёжики"}).errCode(t); c != "name_required" {
		t.Fatal(c)
	}

	// Постоянная команда: Аня создаёт, Борис вступает по приглашению.
	var crew crewDTO
	ts.must(201, "POST", "/api/v1/crews", anya, map[string]string{"name": "Ёжики"}).json(t, &crew)
	if !crew.Captain || crew.Invite == "" || len(crew.Members) != 1 {
		t.Fatalf("команда: %+v", crew)
	}
	var info struct {
		Name    string   `json:"name"`
		Members []string `json:"members"`
	}
	ts.must(200, "GET", "/api/v1/crew-invites/"+crew.Invite, "", nil).json(t, &info)
	if info.Name != "Ёжики" || len(info.Members) != 1 {
		t.Fatalf("приглашение: %+v", info)
	}
	ts.must(200, "POST", "/api/v1/crew-invites/"+crew.Invite+"/join", boris, nil)
	ts.must(403, "PATCH", "/api/v1/crews/"+crew.ID, boris, map[string]string{"name": "Ежи"}) // не капитан

	// Аня записывает команду на игру одной кнопкой.
	var gm gameMeDTO
	ts.must(200, "GET", game+"/me", anya, nil).json(t, &gm)
	if gm.Joined != nil || len(gm.FreeCrews) != 1 || len(gm.MyTeams) != 0 {
		t.Fatalf("до записи: %+v", gm)
	}
	ts.must(403, "POST", game+"/teams", boris, map[string]string{"crew_id": crew.ID}) // записывает капитан
	var capCred credentialsDTO
	ts.must(201, "POST", game+"/teams", anya, map[string]string{"crew_id": crew.ID}).json(t, &capCred)
	var again credentialsDTO
	ts.must(200, "POST", game+"/teams", anya, map[string]string{"team_name": "Другая"}).json(t, &again)
	if again.Token != capCred.Token {
		t.Fatal("повторная запись дала другого игрока")
	}

	// Борис вступает кнопкой, без кода.
	ts.must(200, "GET", game+"/me", boris, nil).json(t, &gm)
	if gm.Joined != nil || len(gm.MyTeams) != 1 || !gm.MyTeams[0].Joinable || len(gm.FreeCrews) != 0 {
		t.Fatalf("Борис до вступления: %+v", gm)
	}
	var bCred credentialsDTO
	ts.must(201, "POST", game+"/join", boris, map[string]string{"team_id": gm.MyTeams[0].ID}).json(t, &bCred)
	if bCred.TeamID != capCred.TeamID {
		t.Fatal("не та команда")
	}
	ts.must(403, "POST", game+"/join", vera, map[string]string{"team_id": capCred.TeamID}) // Вера не в составе

	// Вера — по приглашению капитана в игре; попадает и в постоянную команду.
	var vCred credentialsDTO
	ts.must(201, "POST", game+"/join", vera, map[string]string{"invite_code": capCred.InviteCode}).json(t, &vCred)
	var me meDTO
	ts.must(200, "GET", "/api/v1/me", vera, nil).json(t, &me)
	if len(me.Crews) != 1 || me.Crews[0].ID != crew.ID || len(me.Games) != 1 || me.Games[0].Token != vCred.Token || me.Games[0].Team != "Ёжики" {
		t.Fatalf("профиль Веры: %+v", me)
	}

	// Новая команда по названию сразу становится постоянной.
	gena := ts.account("Гена")
	var gCred credentialsDTO
	ts.must(201, "POST", game+"/teams", gena, map[string]string{"team_name": "Совы"}).json(t, &gCred)
	ts.must(200, "GET", "/api/v1/me", gena, nil).json(t, &me)
	if len(me.Crews) != 1 || me.Crews[0].Name != "Совы" || !me.Crews[0].Captain {
		t.Fatalf("команда Гены: %+v", me.Crews)
	}

	// Состав: капитан уходит — капитаном становится следующий; ушёл последний — команды нет.
	ts.must(204, "DELETE", "/api/v1/crews/"+crew.ID+"/members/"+mustAccount(t, ts, anya).ID, anya, nil)
	var c2 crewDTO
	ts.must(200, "PATCH", "/api/v1/crews/"+crew.ID, boris, map[string]string{"name": "Ежи"}).json(t, &c2)
	if !c2.Captain || len(c2.Members) != 2 {
		t.Fatalf("после ухода капитана: %+v", c2)
	}
	ts.must(403, "DELETE", "/api/v1/crews/"+crew.ID+"/members/"+mustAccount(t, ts, boris).ID, vera, nil) // не капитан
	ts.must(204, "DELETE", "/api/v1/crews/"+crew.ID+"/members/"+mustAccount(t, ts, vera).ID, boris, nil)
	ts.must(204, "DELETE", "/api/v1/crews/"+crew.ID+"/members/"+mustAccount(t, ts, boris).ID, boris, nil)
	ts.must(404, "GET", "/api/v1/crew-invites/"+crew.Invite, "", nil)
}

func mustAccount(t *testing.T, ts *testServer, token string) accountDTO {
	t.Helper()
	var me meDTO
	ts.must(200, "GET", "/api/v1/me", token, nil).json(t, &me)
	return me.Account
}
