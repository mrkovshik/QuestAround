package httpapi

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"questaround/internal/core"
	"questaround/internal/scenario"
	"questaround/internal/store"
)

// Список игр для главной страницы: игры, которые ведущий показал в списке
// (вкладка «Регистрация» → «Анонс»), кроме завершённых. Каждый запрос
// поднимал бы акторы всех недавних игр, поэтому ответ кэшируется ненадолго.

const (
	gamesWindow   = 120 * 24 * time.Hour // игры старше (по дате создания) не ищем
	gamesCacheTTL = 30 * time.Second
	maxDescLen    = 400
)

type publicGameDTO struct {
	Code        string     `json:"code"`
	Title       string     `json:"title"`
	City        string     `json:"city,omitempty"`
	StartsAt    *time.Time `json:"starts_at,omitempty"`
	Note        string     `json:"note,omitempty"`
	Description string     `json:"description,omitempty"`
	Status      string     `json:"status"`
	Solo        bool       `json:"solo,omitempty"`
	RegOpen     bool       `json:"registration_open"`
	Teams       int        `json:"teams"`
	MaxTeams    int        `json:"max_teams,omitempty"`
}

type gamesCache struct {
	mu    sync.Mutex
	at    time.Time
	games []publicGameDTO
}

func (c *gamesCache) reset() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) {
	c := &s.games
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.now()
	if c.at.IsZero() || now.Sub(c.at) > gamesCacheTTL {
		games, err := s.collectGames(r, now)
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		c.games, c.at = games, now
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, c.games)
}

func (s *Server) collectGames(r *http.Request, now time.Time) ([]publicGameDTO, error) {
	runs, err := s.cfg.Store.ListRuns(r.Context(), store.DefaultOrg)
	if err != nil {
		return nil, err
	}
	out := []publicGameDTO{}
	for _, run := range runs {
		if run.CreatedAt.Before(now.Add(-gamesWindow)) {
			continue
		}
		rn, err := s.cfg.Runners.Get(r.Context(), run.ID)
		if err != nil {
			continue // битая игра не должна ронять главную
		}
		var d publicGameDTO
		ok := false
		_ = rn.Read(r.Context(), func(g *core.Game) {
			if !g.Listing.Listed || g.Status == core.RunStatusFinished {
				return
			}
			ok = true
			d = publicGameDTO{
				Code:        run.PublicCode,
				Title:       runTitle(run, g),
				City:        g.Listing.City,
				StartsAt:    g.Listing.StartsAt,
				Note:        g.Listing.Note,
				Description: clip(strings.TrimSpace(g.Scenario.Description), maxDescLen),
				Status:      string(g.Status),
				Solo:        g.Scenario.Participants.Mode == scenario.ParticipantsSolo,
				Teams:       len(g.ActiveTeams()),
				MaxTeams:    g.Registration.MaxTeams,
			}
			d.RegOpen = g.Status == core.RunStatusPending && !g.Registration.Closed &&
				(d.MaxTeams == 0 || d.Teams < d.MaxTeams)
		})
		if ok {
			out = append(out, d)
		}
	}
	// Сначала идущие, потом по дате старта; без даты — в конце.
	slices.SortStableFunc(out, func(a, b publicGameDTO) int {
		if ar, br := a.Status == string(core.RunStatusRunning), b.Status == string(core.RunStatusRunning); ar != br {
			if ar {
				return -1
			}
			return 1
		}
		switch {
		case a.StartsAt == nil && b.StartsAt == nil:
			return 0
		case a.StartsAt == nil:
			return 1
		case b.StartsAt == nil:
			return -1
		}
		return cmp.Compare(a.StartsAt.UnixNano(), b.StartsAt.UnixNano())
	})
	return out, nil
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n])) + "…"
}
