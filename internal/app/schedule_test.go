package app

import (
	"testing"
	"time"
)

func TestDueWeekly(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Moscow")
	at := func(s string) time.Time { tt, _ := time.ParseInLocation("2006-01-02 15:04", s, loc); return tt }
	// Sunday 2026-12-20 03:00.
	if dueWeekly(at("2026-12-20 02:59"), 0, "03:00", at("2026-12-13 03:00")) {
		t.Fatal("not yet")
	}
	if !dueWeekly(at("2026-12-20 03:00"), 0, "03:00", at("2026-12-13 03:00")) {
		t.Fatal("due at slot")
	}
	if dueWeekly(at("2026-12-20 03:05"), 0, "03:00", at("2026-12-20 03:00")) {
		t.Fatal("already ran")
	}
	// Server was off on Sunday: runs on Monday's first check.
	if !dueWeekly(at("2026-12-21 09:00"), 0, "03:00", at("2026-12-13 03:00")) {
		t.Fatal("missed slot should run")
	}
	if n := nextWeekly(at("2026-12-16 12:00"), 0, "18:00"); n.Format("2006-01-02 15:04") != "2026-12-20 18:00" {
		t.Fatalf("next %v", n)
	}
}
