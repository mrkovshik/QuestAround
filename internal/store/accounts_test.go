package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestAccounts(t *testing.T) {
	forEachStore(t, func(t *testing.T, s Store) {
		ctx := context.Background()
		as, ok := s.(AccountStore)
		if !ok {
			t.Fatal("хранилище не реализует AccountStore")
		}
		uniq := fmt.Sprint(time.Now().UnixNano()) // базу между запусками не чистим
		email := "a" + uniq + "@example.com"

		// Коды входа.
		if _, err := as.GetLoginCode(ctx, email); !errors.Is(err, ErrNotFound) {
			t.Fatalf("кода ещё нет: %v", err)
		}
		now := time.Now().UTC().Truncate(time.Second)
		if err := as.PutLoginCode(ctx, LoginCode{Email: email, CodeHash: "h1", SentAt: now, ExpiresAt: now.Add(time.Minute)}); err != nil {
			t.Fatal(err)
		}
		_ = as.BumpLoginAttempts(ctx, email)
		_ = as.BumpLoginAttempts(ctx, email)
		c, err := as.GetLoginCode(ctx, email)
		if err != nil || c.Attempts != 2 || c.CodeHash != "h1" || !c.ExpiresAt.Equal(now.Add(time.Minute)) {
			t.Fatalf("код: %+v %v", c, err)
		}
		_ = as.PutLoginCode(ctx, LoginCode{Email: email, CodeHash: "h2", SentAt: now, ExpiresAt: now})
		if c, _ = as.GetLoginCode(ctx, email); c.Attempts != 0 || c.CodeHash != "h2" {
			t.Fatalf("новый код не сбросил попытки: %+v", c)
		}
		_ = as.DeleteLoginCode(ctx, email)
		if _, err := as.GetLoginCode(ctx, email); !errors.Is(err, ErrNotFound) {
			t.Fatal("код не удалён")
		}

		// Учётки и сессии.
		a, err := as.EnsureAccount(ctx, email)
		if err != nil || a.Email != email || a.Name != "" {
			t.Fatalf("учётка: %+v %v", a, err)
		}
		again, _ := as.EnsureAccount(ctx, email)
		if again.ID != a.ID {
			t.Fatal("вторая учётка на тот же адрес")
		}
		if err := as.SetAccountName(ctx, a.ID, "Аня"); err != nil {
			t.Fatal(err)
		}
		if err := as.CreateSession(ctx, a.ID, "s"+uniq); err != nil {
			t.Fatal(err)
		}
		got, err := as.AccountBySession(ctx, "s"+uniq)
		if err != nil || got.ID != a.ID || got.Name != "Аня" {
			t.Fatalf("по сессии: %+v %v", got, err)
		}
		_ = as.DeleteSession(ctx, "s"+uniq)
		if _, err := as.AccountBySession(ctx, "s"+uniq); !errors.Is(err, ErrNotFound) {
			t.Fatal("сессия не удалена")
		}

		// Команды.
		b, _ := as.EnsureAccount(ctx, "b"+uniq+"@example.com")
		_ = as.SetAccountName(ctx, b.ID, "Борис")
		cr, err := as.CreateCrew(ctx, "Ёжики", a.ID, "I"+uniq)
		if err != nil || len(cr.Members) != 1 || cr.Members[0].Name != "Аня" || cr.CaptainID != a.ID {
			t.Fatalf("команда: %+v %v", cr, err)
		}
		if _, err := as.CreateCrew(ctx, "Дубль", b.ID, "I"+uniq); !errors.Is(err, ErrExists) {
			t.Fatalf("занятый инвайт: %v", err)
		}
		if err := as.AddCrewMember(ctx, cr.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		_ = as.AddCrewMember(ctx, cr.ID, b.ID) // повтор
		byInv, err := as.GetCrewByInvite(ctx, "I"+uniq)
		if err != nil || len(byInv.Members) != 2 || byInv.Members[1].Name != "Борис" {
			t.Fatalf("по инвайту: %+v %v", byInv, err)
		}
		_ = as.RenameCrew(ctx, cr.ID, "Ёжи")
		_ = as.SetCrewInvite(ctx, cr.ID, "J"+uniq)
		_ = as.SetCrewCaptain(ctx, cr.ID, b.ID)
		list, _ := as.ListCrews(ctx, b.ID)
		if len(list) != 1 || list[0].Name != "Ёжи" || list[0].InviteCode != "J"+uniq || list[0].CaptainID != b.ID {
			t.Fatalf("список: %+v", list)
		}
		_ = as.RemoveCrewMember(ctx, cr.ID, a.ID)
		if list, _ = as.ListCrews(ctx, a.ID); len(list) != 0 {
			t.Fatalf("после выхода: %+v", list)
		}

		// Участие в играх.
		run := newRun(t, s)
		e := Entry{AccountID: b.ID, RunID: run.ID, PlayerID: "p", TeamID: "t", Token: "tok"}
		if err := as.AddEntry(ctx, e); err != nil {
			t.Fatal(err)
		}
		e.PlayerID = "p2" // вступил заново — запись заменяется
		if err := as.AddEntry(ctx, e); err != nil {
			t.Fatal(err)
		}
		if err := as.LinkRunCrew(ctx, run.ID, "t", cr.ID); err != nil {
			t.Fatal(err)
		}
		if m, _ := as.RunCrews(ctx, run.ID); m["t"] != cr.ID {
			t.Fatalf("связь команд: %v", m)
		}
		if got, err := as.GetEntry(ctx, b.ID, run.ID); err != nil || got.Token != "tok" || got.PlayerID != "p2" {
			t.Fatalf("запись: %+v %v", got, err)
		}
		_ = s.SetRunDeleted(ctx, run.ID, &now)
		if es, _ := as.ListEntries(ctx, b.ID); len(es) != 0 {
			t.Fatalf("игра в корзине в списке: %+v", es)
		}
		_ = s.PurgeRun(ctx, run.ID)
		if _, err := as.GetEntry(ctx, b.ID, run.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("запись пережила удаление игры")
		}
		_ = as.DeleteCrew(ctx, cr.ID)
		if _, err := as.GetCrew(ctx, cr.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("команда не удалена")
		}
	})
}
