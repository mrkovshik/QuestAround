package httpapi

import "testing"

func TestPublicGames(t *testing.T) {
	ts := newTestServer(t)
	var sv scenarioVersionDTO
	ts.must(201, "POST", "/admin/v1/scenarios", adminToken, slivYAML).json(t, &sv)
	newRun := func() runDTO {
		var run runDTO
		ts.must(201, "POST", "/admin/v1/runs", adminToken, map[string]string{"scenario_version_id": sv.ID}).json(t, &run)
		return run
	}
	hidden, late, early, undated := newRun(), newRun(), newRun(), newRun()
	_ = hidden

	var games []publicGameDTO
	ts.must(200, "GET", "/api/v1/games", "", nil).json(t, &games)
	if len(games) != 0 {
		t.Fatalf("скрытые игры в списке: %+v", games)
	}

	ts.must(200, "PUT", "/admin/v1/runs/"+late.ID+"/listing", adminToken, map[string]any{
		"city": "Нови-Сад", "listed": true, "starts_at": "2027-06-01T10:00:00+02:00", "note": "Сбор у собора"})
	ts.must(200, "PUT", "/admin/v1/runs/"+early.ID+"/listing", adminToken, map[string]any{
		"city": "Нови-Сад", "listed": true, "starts_at": "2027-05-01T10:00:00+02:00"})
	ts.must(200, "PUT", "/admin/v1/runs/"+undated.ID+"/listing", adminToken, map[string]any{"listed": true})

	ts.must(200, "GET", "/api/v1/games", "", nil).json(t, &games)
	if len(games) != 3 || games[0].Code != early.PublicCode || games[1].Code != late.PublicCode || games[2].Code != undated.PublicCode {
		t.Fatalf("порядок: %+v", games)
	}
	g := games[1]
	if g.City != "Нови-Сад" || g.Note != "Сбор у собора" || g.StartsAt == nil || g.StartsAt.UTC().Hour() != 8 || !g.RegOpen || g.Status != "pending" {
		t.Fatalf("карточка: %+v", g)
	}

	var info gameInfoDTO
	ts.must(200, "GET", "/api/v1/games/"+late.PublicCode, "", nil).json(t, &info)
	if info.Note != "Сбор у собора" || info.StartsAt == nil {
		t.Fatalf("анонс на странице игры: %+v", info)
	}

	// Изменение витрины видно сразу, без ожидания кэша.
	ts.must(200, "PUT", "/admin/v1/runs/"+late.ID+"/listing", adminToken, map[string]any{"listed": false})
	ts.must(200, "GET", "/api/v1/games", "", nil).json(t, &games)
	if len(games) != 2 {
		t.Fatalf("скрытая игра осталась: %+v", games)
	}
}
