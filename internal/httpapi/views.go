package httpapi

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"questaround/internal/core"
	"questaround/internal/scenario"
)

// DTO: то, что видит клиент. Коды ответов, регэкспы и координаты гео-точек
// игрокам не отдаются никогда.

type standingDTO struct {
	Rank       int    `json:"rank"`
	TeamID     string `json:"team_id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Points     int    `json:"points"`
	Levels     int    `json:"levels"`
	ElapsedSec int64  `json:"elapsed_sec"`
	PenaltySec int64  `json:"penalty_sec,omitempty"`
	BonusSec   int64  `json:"bonus_sec,omitempty"`
	Finished   bool   `json:"finished"`
}

func standingsDTO(st []core.Standing) []standingDTO {
	out := make([]standingDTO, len(st))
	for i, s := range st {
		out[i] = standingDTO{
			Rank: s.Rank, TeamID: s.TeamID, Name: s.Name, Status: string(s.Status),
			Points: s.Points, Levels: s.Levels, ElapsedSec: int64(s.Elapsed / time.Second), Finished: s.Finished,
			PenaltySec: int64(s.Penalty / time.Second), BonusSec: int64(s.Bonus / time.Second),
		}
	}
	return out
}

type messageDTO struct {
	At       time.Time `json:"at"`
	Text     string    `json:"text"`
	MediaURL string    `json:"media_url,omitempty"`
}

func messagesDTO(ms []core.Message) []messageDTO {
	out := make([]messageDTO, len(ms))
	for i, m := range ms {
		out[i] = messageDTO{At: m.At, Text: m.Text, MediaURL: mediaURL(m.MediaKey)}
	}
	return out
}

type answerSlotDTO struct {
	Index   int      `json:"index"`
	Type    string   `json:"type"` // code | geo | photo | text
	Options []string `json:"options,omitempty"`
	Solved  bool     `json:"solved"`
	Pending bool     `json:"pending"`
}

type hintDTO struct {
	Index         int        `json:"index"`
	Opened        bool       `json:"opened"`
	Text          string     `json:"text,omitempty"`
	OnRequest     bool       `json:"on_request"`
	PenaltySec    int64      `json:"penalty_sec,omitempty"`
	PenaltyPoints int        `json:"penalty_points,omitempty"`
	OpensAt       *time.Time `json:"opens_at,omitempty"`
	AvailableAt   *time.Time `json:"available_at,omitempty"` // кнопка по запросу появится в это время
	Media         []string   `json:"media,omitempty"`        // только у открытых
}

type bonusDTO struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Points  int      `json:"points"`
	Done    bool     `json:"done"`
	Pending bool     `json:"pending"`
	Media   []string `json:"media,omitempty"`
	TimeSec int64    `json:"time_sec,omitempty"` // сколько вычитается из времени
}

type levelDTO struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Task        string             `json:"task"`
	Media       []string           `json:"media,omitempty"`
	Points      int                `json:"points"`
	Open        bool               `json:"open"`
	OpenedAt    time.Time          `json:"opened_at"`
	CompletedAt *time.Time         `json:"completed_at,omitempty"`
	Required    int                `json:"required"`
	Solved      int                `json:"solved"`
	Answers     []answerSlotDTO    `json:"answers"`
	Hints       []hintDTO          `json:"hints"`
	Bonuses     []bonusDTO         `json:"bonuses,omitempty"`
	Location    *locationDTO       `json:"location,omitempty"`   // слив локации, если есть в сценарии
	Skip        *penaltyDTO        `json:"skip,omitempty"`       // слив уровня, если есть в сценарии
	Skipped     bool               `json:"skipped,omitempty"`    // уровень слит
	RateLimit   *levelRateLimitDTO `json:"rate_limit,omitempty"` // своя защита от перебора
}

// levelRateLimitDTO — правило защиты уровня и текущая блокировка.
type levelRateLimitDTO struct {
	WrongAnswers  int        `json:"wrong_answers"`
	PerSec        int64      `json:"per_sec"`
	Action        string     `json:"action"` // block | penalty
	BlockSec      int64      `json:"block_sec,omitempty"`
	PenaltySec    int64      `json:"penalty_sec,omitempty"`
	PenaltyPoints int        `json:"penalty_points,omitempty"`
	Wrong         int        `json:"wrong"`                   // неверных кодов в текущем окне
	BlockedUntil  *time.Time `json:"blocked_until,omitempty"` // block: ввод закрыт до
}

func levelRateLimitView(rl *scenario.RateLimit, ls *core.LevelState) *levelRateLimitDTO {
	if rl == nil {
		return nil
	}
	d := &levelRateLimitDTO{WrongAnswers: rl.WrongAnswers, PerSec: int64(rl.Per.D() / time.Second), Action: string(rl.Action)}
	if rl.Action == scenario.RateLimitBlock {
		d.BlockSec = int64(rl.BlockDuration() / time.Second)
	} else {
		pen := penaltyView(rl.Penalty)
		d.PenaltySec, d.PenaltyPoints = pen.PenaltySec, pen.PenaltyPoints
	}
	if ls != nil {
		d.Wrong = len(ls.Wrong)
		if ls.IsOpen() {
			d.BlockedUntil = timePtr(ls.BlockedUntil)
		}
	}
	return d
}

type penaltyDTO struct {
	PenaltySec    int64      `json:"penalty_sec,omitempty"`
	PenaltyPoints int        `json:"penalty_points,omitempty"`
	AvailableAt   *time.Time `json:"available_at,omitempty"` // кнопка появится в это время
}

func penaltyView(p *scenario.Penalty) penaltyDTO {
	if p == nil {
		return penaltyDTO{}
	}
	return penaltyDTO{PenaltySec: int64(p.Time.D() / time.Second), PenaltyPoints: p.Points}
}

// locationDTO — слив локации; место отдаётся только после слива.
type locationDTO struct {
	penaltyDTO
	Revealed bool     `json:"revealed"`
	Text     string   `json:"text,omitempty"`
	Lat      *float64 `json:"lat,omitempty"`
	Lng      *float64 `json:"lng,omitempty"`
}

func clientAnswerType(t scenario.AnswerType) string {
	switch t {
	case scenario.AnswerCode, scenario.AnswerRegex, scenario.AnswerChoice:
		return "code"
	}
	return string(t)
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func levelView(sl *scenario.Level, ls *core.LevelState, team *core.Team) levelDTO {
	d := levelDTO{
		ID: sl.ID, Title: sl.Title, Task: sl.Task, Media: sl.Media, Points: sl.Points,
		Open: ls.IsOpen(), OpenedAt: ls.OpenedAt, CompletedAt: timePtr(ls.CompletedAt),
		Required: sl.Require.Needed(len(sl.Answers)), Solved: ls.SolvedCount(),
		Answers: []answerSlotDTO{}, Hints: []hintDTO{}, Skipped: ls.Skipped,
		RateLimit: levelRateLimitView(sl.RateLimit, ls),
	}
	if sl.Location != nil {
		loc := &locationDTO{penaltyDTO: penaltyView(sl.Location.Penalty), Revealed: ls.LocationRevealed}
		if d := sl.Location.AvailableAfter.D(); d > 0 && ls.IsOpen() {
			loc.AvailableAt = timePtr(ls.OpenedAt.Add(d))
		}
		if ls.LocationRevealed {
			loc.Text = sl.Location.Text
			if pt := sl.LocationPoint(); pt != nil {
				loc.Lat, loc.Lng = &pt[0], &pt[1]
			}
		}
		d.Location = loc
	}
	if sl.Skip != nil {
		sk := penaltyView(sl.Skip.Penalty)
		if d := sl.Skip.AvailableAfter.D(); d > 0 && ls.IsOpen() {
			sk.AvailableAt = timePtr(ls.OpenedAt.Add(d))
		}
		d.Skip = &sk
	}
	for i, a := range sl.Answers {
		slot := answerSlotDTO{Index: i, Type: clientAnswerType(a.Type), Solved: ls.Solved[i], Pending: ls.Pending[i] != 0}
		if a.Type == scenario.AnswerChoice {
			slot.Options = a.Options
		}
		d.Answers = append(d.Answers, slot)
	}
	for i, h := range sl.Hints {
		hd := hintDTO{Index: i, Opened: ls.Hints[i], OnRequest: h.OnRequest}
		if hd.Opened {
			hd.Text, hd.Media = h.Text, h.Media
		}
		if h.Penalty != nil {
			hd.PenaltySec = int64(h.Penalty.Time.D() / time.Second)
			hd.PenaltyPoints = h.Penalty.Points
		}
		if h.IsAuto() && !hd.Opened && ls.IsOpen() {
			hd.OpensAt = timePtr(ls.OpenedAt.Add(h.After.D()))
		}
		if h.OnRequest && h.AvailableAfter > 0 && !hd.Opened && ls.IsOpen() {
			hd.AvailableAt = timePtr(ls.OpenedAt.Add(h.AvailableAfter.D()))
		}
		d.Hints = append(d.Hints, hd)
	}
	for _, b := range sl.Bonuses {
		d.Bonuses = append(d.Bonuses, bonusDTO{
			ID: b.ID, Title: b.Title, Type: clientAnswerType(b.Answer.Type), Points: b.Points,
			Done: team.Bonuses[b.ID], Pending: team.PendingBonus[b.ID] != 0, Media: b.Media,
			TimeSec: int64(b.Time.D() / time.Second),
		})
	}
	return d
}

// openedLevels — открытые уровни команды по времени открытия.
func openedLevels(g *core.Game, team *core.Team) []levelDTO {
	out := []levelDTO{}
	for i := range g.Scenario.Levels {
		sl := &g.Scenario.Levels[i]
		if ls := team.Levels[sl.ID]; ls != nil {
			out = append(out, levelView(sl, ls, team))
		}
	}
	slices.SortStableFunc(out, func(a, b levelDTO) int { return a.OpenedAt.Compare(b.OpenedAt) })
	return out
}

type playerDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Captain bool   `json:"captain"`
}

func playersDTO(g *core.Game, team *core.Team) []playerDTO {
	out := []playerDTO{}
	for _, p := range g.ActivePlayers(team.ID) {
		out = append(out, playerDTO{ID: p.ID, Name: p.Name, Captain: p.ID == team.CaptainID})
	}
	return out
}

type teamDTO struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Status     string      `json:"status"`
	InviteCode string      `json:"invite_code,omitempty"`
	Players    []playerDTO `json:"players"`
	CaptainID  string      `json:"captain_id,omitempty"`
}

func teamView(g *core.Game, team *core.Team) teamDTO {
	return teamDTO{
		ID: team.ID, Name: team.Name, Status: string(team.Status), InviteCode: team.InviteCode,
		Players: playersDTO(g, team), CaptainID: team.CaptainID,
	}
}

// scoreItemDTO — строка расшифровки баллов.
type scoreItemDTO struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"` // level | bonus | hint | adjust
	Title   string    `json:"title"`
	Points  int       `json:"points"`
	TimeSec int64     `json:"time_sec"`
	Reason  string    `json:"reason,omitempty"`
}

func ledgerView(g *core.Game, team *core.Team) []scoreItemDTO {
	title := func(levelID string) string {
		for _, l := range g.Scenario.Levels {
			if l.ID == levelID {
				return cmp.Or(l.Title, l.ID)
			}
		}
		return levelID
	}
	bonusTitle := func(levelID, bonusID string) string {
		for _, l := range g.Scenario.Levels {
			if l.ID != levelID {
				continue
			}
			for _, b := range l.Bonuses {
				if b.ID == bonusID {
					return cmp.Or(b.Title, b.ID)
				}
			}
		}
		return bonusID
	}
	out := make([]scoreItemDTO, 0, len(team.Ledger))
	for _, e := range team.Ledger {
		it := scoreItemDTO{At: e.At, Kind: e.Kind, Points: e.Points, TimeSec: int64(e.Time / time.Second), Reason: e.Reason}
		switch e.Kind {
		case "level":
			it.Title = "Уровень «" + title(e.LevelID) + "»"
		case "bonus":
			it.Title = "Бонус «" + bonusTitle(e.LevelID, e.BonusID) + "»"
		case "hint":
			it.Title = "Подсказка " + strconv.Itoa(e.HintIdx+1) + " — «" + title(e.LevelID) + "»"
		case "adjust":
			it.Title = "Решение ведущего"
		case "location":
			it.Title = "Слив локации — «" + title(e.LevelID) + "»"
		case "skip":
			it.Title = "Слив уровня — «" + title(e.LevelID) + "»"
		case "rate_limit":
			it.Title = "Перебор кодов — «" + title(e.LevelID) + "»"
		}
		out = append(out, it)
	}
	return out
}

type resultsDTO struct {
	Approved   bool      `json:"approved"`
	At         time.Time `json:"at"`
	Message    string    `json:"message,omitempty"`
	Rank       int       `json:"rank,omitempty"` // место команды игрока
	Teams      int       `json:"teams"`
	Points     int       `json:"points"`
	ElapsedSec int64     `json:"elapsed_sec"`
}

func resultsFor(g *core.Game, teamID string) *resultsDTO {
	if g.Results == nil {
		return nil
	}
	d := &resultsDTO{Approved: true, At: g.Results.At, Message: g.Results.Message, Teams: len(g.Results.Standings)}
	for _, st := range g.Results.Standings {
		if st.TeamID == teamID {
			d.Rank, d.Points, d.ElapsedSec = st.Rank, st.Points, int64(st.Elapsed/time.Second)
		}
	}
	return d
}

type playerStateDTO struct {
	Seq       int64  `json:"seq"`
	RunStatus string `json:"run_status"`
	Title     string `json:"title"`

	Team        teamDTO    `json:"team"`
	PlayerID    string     `json:"player_id"`
	IsCaptain   bool       `json:"is_captain"`
	StartAt     *time.Time `json:"start_at,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	TimeLimitAt *time.Time `json:"time_limit_at,omitempty"`
	Points      int        `json:"points"`
	PenaltySec  int64      `json:"penalty_sec"`
	BonusSec    int64      `json:"bonus_sec"`
	ElapsedSec  int64      `json:"elapsed_sec"` // итог: чистое + штрафы − бонусы (может быть < 0)
	CleanSec    int64      `json:"clean_sec"`   // чистое время
	LevelsDone  int        `json:"levels_done"`
	LevelsTotal int        `json:"levels_total"`

	Levels       []levelDTO     `json:"levels"`
	Messages     []messageDTO   `json:"messages"`
	HintRequests string         `json:"hint_requests"`
	Score        []scoreItemDTO `json:"score"`
	ScoringRule  string         `json:"scoring_rule"`
	ScoringMode  string         `json:"scoring_mode"`
	Results      *resultsDTO    `json:"results,omitempty"`
	Chat         []chatDTO      `json:"chat"`
	SOS          []sosDTO       `json:"sos"`
	HostContact  string         `json:"host_contact,omitempty"`
	Photos       []photoDTO     `json:"photos"`
	// VKURL — диалог с сообществом VK, если VK-бот включён (запасной канал).
	VKURL       string `json:"vk_url,omitempty"`
	Leaderboard struct {
		Visible bool `json:"visible"`
		Frozen  bool `json:"frozen"`
		Final   bool `json:"final"`
	} `json:"leaderboard"`
}

func playerStateView(g *core.Game, title, playerID string, team *core.Team, now time.Time) playerStateDTO {
	d := playerStateDTO{
		Seq: g.Seq(), RunStatus: string(g.Status), Title: title,
		Team: teamView(g, team), PlayerID: playerID, IsCaptain: team.CaptainID == playerID,
		StartedAt: timePtr(team.StartedAt), FinishedAt: timePtr(team.FinishedAt),
		Points: team.Points, PenaltySec: int64(team.PenaltyTime / time.Second), BonusSec: int64(team.BonusTime / time.Second),
		ElapsedSec: int64(g.Elapsed(team, now) / time.Second),
		CleanSec:   int64(g.CleanElapsed(team, now) / time.Second),
		LevelsDone: team.LevelsDone, LevelsTotal: len(g.Scenario.Levels),
		Levels:       openedLevels(g, team),
		Messages:     messagesDTO(g.Messages),
		HintRequests: string(g.Scenario.Participants.HintRequests),
		Score:        ledgerView(g, team),
		ScoringRule:  g.ScoringRule(),
		ScoringMode:  string(g.Scenario.Scoring.Mode),
		Results:      resultsFor(g, team.ID),
		Chat:         chatView(g, team),
		SOS:          sosForTeam(g, team.ID),
		HostContact:  g.HostContact,
		Photos:       teamPhotos(g, team.ID),
	}
	if team.Status == core.TeamStatusScheduled {
		d.StartAt = timePtr(team.ScheduledAt)
	}
	if limit := g.Scenario.Timing.TimeLimit.D(); limit > 0 && !team.StartedAt.IsZero() {
		d.TimeLimitAt = timePtr(team.StartedAt.Add(limit))
	}
	d.Leaderboard.Visible = g.LeaderboardVisible(team.ID)
	d.Leaderboard.Frozen = g.Leaderboard.Frozen && g.Status != core.RunStatusFinished
	d.Leaderboard.Final = g.Results != nil
	return d
}

// --- ведущий ---

type currentLevelDTO struct {
	LevelID     string     `json:"level_id"`
	Title       string     `json:"title"`
	OpenedAt    time.Time  `json:"opened_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Solved      int        `json:"solved"`
	Required    int        `json:"required"`
	HintsOpened int        `json:"hints_opened"`
	HintsTotal  int        `json:"hints_total"`
	Skipped     bool       `json:"skipped,omitempty"`  // уровень слит
	LocationOut bool       `json:"location,omitempty"` // слита локация
	Wrong       int        `json:"wrong,omitempty"`    // неверных ответов
	Pending     int        `json:"pending,omitempty"`  // ответов на проверке
	BonusesDone int        `json:"bonuses_done,omitempty"`
	BonusesAll  int        `json:"bonuses_total,omitempty"`
	NextHintAt  *time.Time `json:"next_hint_at,omitempty"` // ближайшая подсказка по таймеру
}

// levelMetaDTO — уровень сценария для сетки прохождения (в порядке сценария).
type levelMetaDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Pin   string `json:"pin,omitempty"`
}

type dashTeamDTO struct {
	teamDTO
	Contact      string            `json:"contact,omitempty"`
	Slot         int               `json:"slot"`
	ScheduledAt  *time.Time        `json:"scheduled_at,omitempty"`
	StartedAt    *time.Time        `json:"started_at,omitempty"`
	FinishedAt   *time.Time        `json:"finished_at,omitempty"`
	FinishReason string            `json:"finish_reason,omitempty"`
	Route        []string          `json:"route,omitempty"`
	Points       int               `json:"points"`
	PenaltySec   int64             `json:"penalty_sec"`
	BonusSec     int64             `json:"bonus_sec"`
	ElapsedSec   int64             `json:"elapsed_sec"`
	LevelsDone   int               `json:"levels_done"`
	LastActivity *time.Time        `json:"last_activity,omitempty"`
	Score        []scoreItemDTO    `json:"score"`
	Chat         []chatDTO         `json:"chat"`
	Current      []currentLevelDTO `json:"current"` // открытые сейчас
	Levels       []currentLevelDTO `json:"levels"`  // все открытые когда-либо, по времени открытия
	// TransferCodes — коды переноса игроков в VK (id игрока → QA-XXXX-XXXX):
	// ведущий диктует код, если у игрока не открывается приложение.
	TransferCodes map[string]string `json:"transfer_codes,omitempty"`
}

type dashboardDTO struct {
	Seq          int64  `json:"seq"`
	RunStatus    string `json:"run_status"`
	LevelsTotal  int    `json:"levels_total"`
	Registration struct {
		Open     bool `json:"open"`
		MaxTeams int  `json:"max_teams"`
	} `json:"registration"`
	Listing struct {
		City     string     `json:"city"`
		Listed   bool       `json:"listed"`
		StartsAt *time.Time `json:"starts_at"`
		Note     string     `json:"note"`
	} `json:"listing"`
	Leaderboard struct {
		Visibility string `json:"visibility"`
		Override   *bool  `json:"override"`
		Frozen     bool   `json:"frozen"`
	} `json:"leaderboard"`
	PendingModeration int      `json:"pending_moderation"`
	ScoringRule       string   `json:"scoring_rule"`
	ScoringMode       string   `json:"scoring_mode"`
	HostContact       string   `json:"host_contact"`
	SOS               []sosDTO `json:"sos"` // все сигналы, новые сверху
	Results           *struct {
		At        time.Time     `json:"at"`
		Message   string        `json:"message,omitempty"`
		Standings []standingDTO `json:"standings"`
	} `json:"results,omitempty"`
	Levels    []levelMetaDTO `json:"levels"` // уровни сценария по порядку
	Teams     []dashTeamDTO  `json:"teams"`
	Withdrawn []teamDTO      `json:"withdrawn,omitempty"`
	Standings []standingDTO  `json:"standings"`
	Messages  []messageDTO   `json:"messages"`
}

func dashboardView(g *core.Game, now time.Time) dashboardDTO {
	d := dashboardDTO{
		Seq: g.Seq(), RunStatus: string(g.Status), LevelsTotal: len(g.Scenario.Levels),
		PendingModeration: len(g.PendingModeration()),
		Standings:         standingsDTO(g.Standings(now)),
		Messages:          messagesDTO(g.Messages),
		ScoringRule:       g.ScoringRule(),
		ScoringMode:       string(g.Scenario.Scoring.Mode),
		HostContact:       g.HostContact,
		SOS:               []sosDTO{},
		Teams:             []dashTeamDTO{},
	}
	for _, sl := range g.Scenario.Levels {
		d.Levels = append(d.Levels, levelMetaDTO{ID: sl.ID, Title: cmp.Or(sl.Title, sl.ID), Pin: string(sl.Pin)})
	}
	for i := len(g.SOS) - 1; i >= 0; i-- {
		d.SOS = append(d.SOS, sosView(g, g.SOS[i]))
	}
	if r := g.Results; r != nil {
		d.Results = &struct {
			At        time.Time     `json:"at"`
			Message   string        `json:"message,omitempty"`
			Standings []standingDTO `json:"standings"`
		}{At: r.At, Message: r.Message, Standings: standingsDTO(r.Standings)}
	}
	d.Registration.Open = !g.Registration.Closed
	d.Registration.MaxTeams = g.Registration.MaxTeams
	d.Listing.City, d.Listing.Listed = g.Listing.City, g.Listing.Listed
	d.Listing.StartsAt, d.Listing.Note = g.Listing.StartsAt, g.Listing.Note
	d.Leaderboard.Visibility = string(g.Scenario.Leaderboard.Visibility)
	d.Leaderboard.Override = g.Leaderboard.Override
	d.Leaderboard.Frozen = g.Leaderboard.Frozen

	for _, id := range g.TeamOrder {
		t := g.Teams[id]
		if t.Status == core.TeamStatusWithdrawn {
			d.Withdrawn = append(d.Withdrawn, teamView(g, t))
			continue
		}
		dt := dashTeamDTO{
			teamDTO: teamView(g, t), Contact: t.Contact, Slot: t.Slot,
			ScheduledAt: timePtr(t.ScheduledAt), StartedAt: timePtr(t.StartedAt), FinishedAt: timePtr(t.FinishedAt),
			FinishReason: t.FinishReason, Route: t.Route, Points: t.Points,
			PenaltySec: int64(t.PenaltyTime / time.Second), BonusSec: int64(t.BonusTime / time.Second), ElapsedSec: int64(g.Elapsed(t, now) / time.Second),
			LevelsDone: t.LevelsDone, LastActivity: timePtr(t.LastActivity),
			Current: []currentLevelDTO{}, Levels: []currentLevelDTO{}, Score: ledgerView(g, t), Chat: chatView(g, t),
		}
		if dt.Players == nil {
			dt.Players = []playerDTO{}
		}
		dt.TransferCodes = map[string]string{}
		for _, p := range g.ActivePlayers(t.ID) {
			dt.TransferCodes[p.ID] = core.TransferCode(p.TokenHash)
		}
		for _, sl := range g.Scenario.Levels {
			ls := t.Levels[sl.ID]
			if ls == nil {
				continue
			}
			opened := 0
			for _, h := range ls.Hints {
				if h {
					opened++
				}
			}
			lv := currentLevelDTO{
				LevelID: sl.ID, Title: cmp.Or(sl.Title, sl.ID), OpenedAt: ls.OpenedAt, CompletedAt: timePtr(ls.CompletedAt),
				Skipped: ls.Skipped, LocationOut: ls.LocationRevealed,
				Solved: ls.SolvedCount(), Required: sl.Require.Needed(len(sl.Answers)),
				HintsOpened: opened, HintsTotal: len(sl.Hints),
				Wrong: ls.WrongTotal, Pending: len(ls.Pending), BonusesAll: len(sl.Bonuses),
			}
			for _, b := range sl.Bonuses {
				if t.Bonuses[b.ID] {
					lv.BonusesDone++
				}
			}
			if ls.IsOpen() {
				for i, h := range sl.Hints {
					if h.IsAuto() && i < len(ls.Hints) && !ls.Hints[i] {
						at := ls.OpenedAt.Add(h.After.D())
						if lv.NextHintAt == nil || at.Before(*lv.NextHintAt) {
							lv.NextHintAt = &at
						}
					}
				}
			}
			dt.Levels = append(dt.Levels, lv)
			if ls.IsOpen() {
				dt.Current = append(dt.Current, lv)
			}
		}
		slices.SortStableFunc(dt.Levels, func(a, b currentLevelDTO) int { return a.OpenedAt.Compare(b.OpenedAt) })
		d.Teams = append(d.Teams, dt)
	}
	return d
}

type moderationDTO struct {
	Seq        int64     `json:"seq"`
	At         time.Time `json:"at"`
	TeamID     string    `json:"team_id"`
	TeamName   string    `json:"team_name"`
	PlayerName string    `json:"player_name,omitempty"`
	LevelID    string    `json:"level_id"`
	LevelTitle string    `json:"level_title"`
	Target     string    `json:"target"` // название бонуса или «Ответ N»
	Kind       string    `json:"kind"`
	Value      string    `json:"value,omitempty"`
	MediaURL   string    `json:"media_url,omitempty"`
}

func moderationView(g *core.Game) []moderationDTO {
	out := []moderationDTO{}
	for _, it := range g.PendingModeration() {
		d := moderationDTO{
			Seq: it.Seq, At: it.At, TeamID: it.TeamID, LevelID: it.LevelID,
			Kind: string(it.Kind), Value: it.Value,
		}
		if t := g.Teams[it.TeamID]; t != nil {
			d.TeamName = t.Name
		}
		if p := g.Players[it.PlayerID]; p != nil {
			d.PlayerName = p.Name
		}
		for _, sl := range g.Scenario.Levels {
			if sl.ID != it.LevelID {
				continue
			}
			d.LevelTitle = sl.Title
			if it.BonusID != "" {
				for _, b := range sl.Bonuses {
					if b.ID == it.BonusID {
						d.Target = "Бонус: " + cmp.Or(b.Title, b.ID)
					}
				}
			} else {
				d.Target = "Ответ " + strconv.Itoa(it.AnswerIdx+1)
			}
		}
		if it.MediaKey != "" {
			d.MediaURL = "/admin/v1/media/" + it.MediaKey
		}
		out = append(out, d)
	}
	return out
}
