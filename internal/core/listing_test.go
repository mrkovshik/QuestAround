package core

import (
	"strings"
	"testing"
	"time"
)

func TestListing(t *testing.T) {
	h := newHarness(t, regYAML)
	h.eq("по умолчанию скрыта", h.g.Listing.Listed, false)
	h.do(SetListing{City: "  Горячий   Ключ ", Listed: true})
	h.eq("город", h.g.Listing.City, "Горячий Ключ")
	h.eq("видна", h.g.Listing.Listed, true)
	h.fail(SetListing{City: strings.Repeat("я", 41)}, ErrBadCommand)
	h.fail(SetListing{Note: strings.Repeat("я", 601)}, ErrBadCommand)
	at := time.Date(2027, 5, 1, 10, 0, 30, 0, time.FixedZone("MSK", 3*3600))
	h.do(SetListing{City: "Горячий Ключ", Listed: true, StartsAt: &at, Note: "  Сбор у фонтана\r\nВзнос 500 ₽ "})
	h.eq("старт в UTC без секунд", h.g.Listing.StartsAt.Format(time.RFC3339), "2027-05-01T07:00:00Z")
	h.eq("анонс", h.g.Listing.Note, "Сбор у фонтана\nВзнос 500 ₽")
	h.do(RegisterTeam{TeamID: "t1", Name: "A", InviteCode: "I1", Captain: np("cap")})
	h.do(StartRun{})
	h.do(SetListing{City: "Нови-Сад"}) // можно и во время игры
	h.eq("город", h.g.Listing.City, "Нови-Сад")
	h.eq("скрыта", h.g.Listing.Listed, false)
	h.eq("дата сброшена", h.g.Listing.StartsAt == nil, true)
	h.checkReplay()
}
