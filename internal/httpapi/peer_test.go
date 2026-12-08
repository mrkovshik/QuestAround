package httpapi

import (
	"strings"
	"testing"
)

func TestPeerRedirect(t *testing.T) {
	ru, rs := newTestServer(t), newTestServer(t)
	rs.api.cfg.PeerURL, rs.api.cfg.PeerPublicURL = ru.srv.URL, "https://quest-around.ru"
	ru.api.cfg.PeerURL, ru.api.cfg.PeerPublicURL = rs.srv.URL, "https://quest-around.online"

	var sv scenarioVersionDTO
	ru.must(201, "POST", "/admin/v1/scenarios", adminToken, e2eYAML).json(t, &sv)
	var run runDTO
	ru.must(201, "POST", "/admin/v1/runs", adminToken, map[string]string{"scenario_version_id": sv.ID}).json(t, &run)

	// у себя игра есть — обычный ответ
	ru.must(200, "GET", "/api/v1/games/"+run.PublicCode, "", nil)
	// у соседа нет, но есть у нас — сосед отвечает «moved» с нашим адресом
	r := rs.must(404, "GET", "/api/v1/games/"+run.PublicCode, "", nil)
	if c := r.errCode(t); c != "moved" || !strings.Contains(string(r.body), `"moved_to":"https://quest-around.ru"`) {
		t.Fatalf("ожидали moved на .ru, получили %s", r.body)
	}
	// нигде нет — обычный not_found, без бесконечных встречных запросов
	if c := rs.must(404, "GET", "/api/v1/games/NOPE42", "", nil).errCode(t); c != "not_found" {
		t.Fatalf("ожидали not_found, получили %s", c)
	}
	// сосед недоступен — тоже просто not_found
	rs.api.cfg.PeerURL = "http://127.0.0.1:1"
	if c := rs.must(404, "GET", "/api/v1/games/"+run.PublicCode, "", nil).errCode(t); c != "not_found" {
		t.Fatalf("сосед лежит: %s", c)
	}
}
