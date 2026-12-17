package api

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSetupRunsOnce(t *testing.T) {
	e := newEnv(t)
	var st struct {
		NeedsSetup bool `json:"needs_setup"`
	}
	e.client().must(200, "GET", "/api/setup", nil).decode(t, &st)
	if !st.NeedsSetup {
		t.Fatal("expected setup needed")
	}
	admin := e.setupFamily()
	if admin.User.Role != "admin" {
		t.Fatalf("role %s", admin.User.Role)
	}
	r := e.client().do("POST", "/api/setup", map[string]any{"admin": map[string]string{"name": "X", "email": "x@example.com", "password": "12345678"}})
	if r.Status != 409 {
		t.Fatalf("second setup: %d", r.Status)
	}
	// Wizard seeded the scale, work types, subjects and the current school year.
	var cat struct {
		Scale struct {
			Amount5 int64 `json:"amount_5"`
		} `json:"scale"`
		Subjects  []struct{ Name string } `json:"subjects"`
		WorkTypes []struct{ Name string } `json:"work_types"`
		Years     []struct {
			Name      string `json:"name"`
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
		} `json:"years"`
	}
	admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
	if cat.Scale.Amount5 != 100 || len(cat.Subjects) != 2 || len(cat.WorkTypes) != 5 {
		t.Fatalf("catalog: %+v", cat)
	}
	if len(cat.Years) != 1 || cat.Years[0].StartDate != "2026-09-01" || cat.Years[0].EndDate != "2027-05-31" {
		t.Fatalf("years: %+v", cat.Years)
	}
}

func TestCSRFAndLogin(t *testing.T) {
	e := newEnv(t)
	admin := e.setupFamily()
	tok := admin.csrf
	admin.csrf = ""
	if r := admin.do("PATCH", "/api/settings", map[string]any{"currency": "$"}); r.Status != 403 || r.code() != "csrf" {
		t.Fatalf("no csrf: %d %s", r.Status, r.Body)
	}
	admin.csrf = tok
	admin.must(200, "PATCH", "/api/settings", map[string]any{"currency": "$"})

	// Child signs in with login + PIN and sees only themselves.
	child := e.client().login("masha", "1234")
	if child.User.Role != "child" {
		t.Fatal("child role")
	}
	var users []map[string]any
	child.must(200, "GET", "/api/users", nil).decode(t, &users)
	if len(users) != 1 {
		t.Fatalf("child sees %d users", len(users))
	}
	child.must(403, "PATCH", "/api/settings", map[string]any{"currency": "€"})
	child.must(204, "POST", "/api/auth/logout", nil)
	child.must(401, "GET", "/api/auth/me", nil)
}

func TestLockoutAfterFailedLogins(t *testing.T) {
	e := newEnv(t)
	e.setupFamily()
	c := e.client()
	for i := 0; i < 5; i++ {
		c.must(401, "POST", "/api/auth/login", map[string]string{"login": "masha", "password": "0000"})
	}
	r := c.do("POST", "/api/auth/login", map[string]string{"login": "masha", "password": "1234"})
	if r.Status != 429 || r.code() != "account_locked" {
		t.Fatalf("expected lockout, got %d %s", r.Status, r.Body)
	}
	e.advance(16 * time.Minute)
	c.login("masha", "1234")
}

func TestInviteFlowAndObserverAccess(t *testing.T) {
	e := newEnv(t)
	admin := e.setupFamily()
	admin.must(200, "PUT", "/api/settings/smtp", map[string]any{"host": "smtp.example.com", "port": 587, "username": "u@example.com", "password": "app-pass"})
	var smtp map[string]any
	admin.must(200, "GET", "/api/settings/smtp", nil).decode(t, &smtp)
	if smtp["password_set"] != true || smtp["password"] != nil {
		t.Fatalf("smtp view leaks or misses password: %v", smtp)
	}

	// Second child that the observer must NOT see.
	var petya struct{ ID int64 }
	admin.must(201, "POST", "/api/children", map[string]string{"name": "Петя", "login": "petya", "pin": "5678"}).decode(t, &petya)
	var kids []struct{ ID int64 }
	admin.must(200, "GET", "/api/children", nil).decode(t, &kids)
	masha := kids[0].ID
	if masha == petya.ID {
		masha = kids[1].ID
	}

	var inv struct {
		Emailed bool   `json:"emailed"`
		Link    string `json:"link"`
	}
	admin.must(201, "POST", "/api/invites", map[string]any{"name": "Бабушка", "email": "granny@example.com", "role": "observer", "child_ids": []int64{masha}}).decode(t, &inv)
	if !inv.Emailed {
		t.Fatal("invite not e-mailed")
	}
	link := e.lastMailLink(t)
	token := link[strings.LastIndex(link, "/")+1:]

	granny := e.client()
	granny.must(200, "GET", "/api/invite-tokens/"+token, nil)
	granny.signedIn(granny.must(201, "POST", "/api/invite-tokens/"+token, map[string]string{"password": "granny-pass"}))
	// One-time link.
	if r := e.client().do("POST", "/api/invite-tokens/"+token, map[string]string{"password": "other-pass"}); r.Status != 409 {
		t.Fatalf("reuse: %d", r.Status)
	}
	granny.must(200, "GET", "/api/users/"+itoa(masha), nil)
	granny.must(404, "GET", "/api/users/"+itoa(petya.ID), nil)
	granny.must(403, "POST", "/api/children", map[string]string{"name": "X", "login": "x", "pin": "1111"})
}

func TestLastAdminCannotBeDemoted(t *testing.T) {
	e := newEnv(t)
	admin := e.setupFamily()
	id := itoa(admin.User.ID)
	if r := admin.do("PATCH", "/api/users/"+id, map[string]any{"role": "parent"}); r.code() != "last_admin" {
		t.Fatalf("demote: %d %s", r.Status, r.Body)
	}
	if r := admin.do("DELETE", "/api/users/"+id, nil); r.code() != "last_admin" {
		t.Fatalf("delete: %d %s", r.Status, r.Body)
	}
	// With a second admin, demotion works.
	admin.must(200, "PUT", "/api/settings/smtp", map[string]any{"host": "smtp.example.com", "port": 587})
	admin.must(201, "POST", "/api/invites", map[string]any{"name": "Мама", "email": "mama@example.com", "role": "admin"})
	link := e.lastMailLink(t)
	e.client().must(201, "POST", "/api/invite-tokens/"+link[strings.LastIndex(link, "/")+1:], map[string]string{"password": "mama-pass1"})
	admin.must(200, "PATCH", "/api/users/"+id, map[string]any{"role": "parent"})
}

func TestCatalogVersions(t *testing.T) {
	e := newEnv(t)
	admin := e.setupFamily()
	var cat struct {
		Subjects []struct {
			ID       int64   `json:"id"`
			Weight   float64 `json:"weight"`
			Versions []struct {
				ID int64 `json:"id"`
			} `json:"versions"`
		} `json:"subjects"`
	}
	admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
	math := cat.Subjects[0]
	admin.must(201, "POST", "/api/subjects/"+itoa(math.ID)+"/weights", map[string]any{"effective_from": "2027-01-10", "value": 2})
	admin.must(409, "POST", "/api/subjects/"+itoa(math.ID)+"/weights", map[string]any{"effective_from": "2027-01-10", "value": 3})
	admin.must(400, "POST", "/api/subjects/"+itoa(math.ID)+"/weights", map[string]any{"effective_from": "2027-01-11", "value": 0})
	admin.must(409, "DELETE", "/api/subjects/"+itoa(math.ID)+"/weights/"+itoa(math.Versions[0].ID), nil)
	admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
	if cat.Subjects[0].Weight != 1.5 || len(cat.Subjects[0].Versions) != 2 {
		t.Fatalf("today's weight must stay 1.5 until 2027-01-10: %+v", cat.Subjects[0])
	}
	// Periods live inside the school year and don't overlap.
	var years []struct{ ID int64 }
	var c2 struct {
		Years []struct{ ID int64 } `json:"years"`
	}
	admin.must(200, "GET", "/api/catalog", nil).decode(t, &c2)
	years = c2.Years
	y := itoa(years[0].ID)
	admin.must(201, "POST", "/api/years/"+y+"/periods", map[string]string{"name": "2 четверть", "start_date": "2026-11-05", "end_date": "2026-12-28"})
	admin.must(409, "POST", "/api/years/"+y+"/periods", map[string]string{"name": "X", "start_date": "2026-12-01", "end_date": "2027-01-15"})
	admin.must(400, "POST", "/api/years/"+y+"/periods", map[string]string{"name": "Лето", "start_date": "2027-06-01", "end_date": "2027-06-30"})
}

// The only admin forgot the password: the server-side command issues a link.
func TestEmergencyResetLink(t *testing.T) {
	e := newEnv(t)
	e.setupFamily()
	ctx := context.Background()
	if _, err := e.app.EmergencyResetLink(ctx, "nobody@example.com", e.srv.URL); err == nil {
		t.Fatal("unknown e-mail must fail")
	}
	list, err := e.app.AdultAccounts(ctx)
	if err != nil || len(list) != 1 || list[0].Email != "pavel@example.com" {
		t.Fatalf("accounts: %v %+v", err, list)
	}
	link, err := e.app.EmergencyResetLink(ctx, " Pavel@Example.com ", e.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimPrefix(link, e.srv.URL+"/reset/")
	c := e.client()
	c.must(200, "POST", "/api/password-reset/"+tok, map[string]string{"password": "brand-new-pass"})
	c.must(409, "POST", "/api/password-reset/"+tok, map[string]string{"password": "another-pass"})
	e.client().login("pavel@example.com", "brand-new-pass")
}
