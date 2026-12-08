package core

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Витрина: показывать ли игру в общем списке (главная страница сайта,
// «Доступные игры» VK-бота), в каком она городе, когда старт и текст анонса. По умолчанию игра скрыта — тестовые игры никто не
// видит; по ссылке или коду она доступна всегда.

const (
	EvListingSet EventType = "listing_set"
	maxCityLen             = 40
	maxNoteLen             = 600
)

type ListingSet struct {
	City     string     `json:"city,omitempty"`
	Listed   bool       `json:"listed,omitempty"`
	StartsAt *time.Time `json:"starts_at,omitempty"`
	Note     string     `json:"note,omitempty"`
}

func (ListingSet) Type() EventType { return EvListingSet }

func init() {
	payloadFactory[EvListingSet] = func() Payload { return &ListingSet{} }
}

// Listing — витрина игры.
type Listing struct {
	City     string
	Listed   bool
	StartsAt *time.Time // запланированный старт; nil — не указан
	Note     string     // анонс: место сбора, взнос, что взять с собой
}

// SetListing — витрина игры (ведущий, в любой момент).
type SetListing struct {
	City     string
	Listed   bool
	StartsAt *time.Time
	Note     string
}

func (SetListing) isCommand() {}

func (g *Game) setListing(t *tx, c SetListing) error {
	city := strings.Join(strings.Fields(c.City), " ")
	note := strings.TrimSpace(strings.ReplaceAll(c.Note, "\r\n", "\n"))
	if utf8.RuneCountInString(city) > maxCityLen || utf8.RuneCountInString(note) > maxNoteLen {
		return ErrBadCommand
	}
	var at *time.Time
	if c.StartsAt != nil && !c.StartsAt.IsZero() {
		v := c.StartsAt.UTC().Truncate(time.Minute)
		at = &v
	}
	t.emit("", "host", "", ListingSet{City: city, Listed: c.Listed, StartsAt: at, Note: note})
	return nil
}

func (g *Game) applyListing(e Event) bool {
	p, ok := e.Payload.(ListingSet)
	if !ok {
		return false
	}
	g.Listing = Listing{City: p.City, Listed: p.Listed, StartsAt: p.StartsAt, Note: p.Note}
	return true
}
