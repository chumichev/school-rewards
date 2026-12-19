package api

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chumichev/school-rewards/internal/app"
)

type fakePush struct {
	mu   sync.Mutex
	sent map[int64][]app.Notification
}

func (f *fakePush) Push(_ context.Context, userID int64, n app.Notification) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent[userID] = append(f.sent[userID], n)
	return 1, nil
}

func TestWeeklyDigest(t *testing.T) {
	e := newEnv(t)
	fp := &fakePush{sent: map[int64][]app.Notification{}}
	e.app.Notifier = fp
	f := e.family(t)
	var petya struct{ ID int64 }
	f.admin.must(201, "POST", "/api/children", map[string]string{"name": "Петя", "login": "petya", "pin": "5678"}).decode(t, &petya)
	f.admin.must(200, "PATCH", "/api/settings", map[string]any{"low_average": 0})

	// Masha's math dropped from 5 to 3.5; Petya is doing fine.
	f.grade(t, map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-11-25"})
	f.grade(t, map[string]any{"subject_id": f.math, "value": 4, "grade_date": "2026-12-08"})
	f.grade(t, map[string]any{"subject_id": f.math, "value": 3, "grade_date": "2026-12-14"})
	f.admin.must(201, "POST", "/api/grades", map[string]any{"child_id": petya.ID, "subject_id": f.math, "value": 5})

	// Grandma observes only Petya.
	f.admin.must(200, "PUT", "/api/settings/smtp", map[string]any{"host": "smtp.example.com", "port": 587})
	f.admin.must(201, "POST", "/api/invites", map[string]any{"name": "Бабушка", "email": "granny@example.com", "role": "observer", "child_ids": []int64{petya.ID}})
	link := e.lastMailLink(t)
	granny := e.client()
	granny.signedIn(granny.must(201, "POST", "/api/invite-tokens/"+link[strings.LastIndex(link, "/")+1:], map[string]string{"password": "granny-pass"}))
	granny.must(200, "PATCH", "/api/auth/me", map[string]any{"notify_email": true})

	if err := e.app.SendDigest(context.Background()); err != nil {
		t.Fatal(err)
	}
	masha := fp.sent[f.child]
	if len(masha) != 1 || !strings.Contains(masha[0].Body, "Математика") || !strings.Contains(masha[0].Body, "3,5") || !strings.Contains(masha[0].URL, "subjects=") {
		t.Fatalf("masha: %+v", masha)
	}
	if p := fp.sent[petya.ID]; len(p) != 1 || !strings.Contains(p[0].Body, "не просел") {
		t.Fatalf("petya cheer: %+v", p)
	}
	if a := fp.sent[f.admin.User.ID]; len(a) != 2 {
		t.Fatalf("parent gets one digest per child: %+v", a)
	}
	g := fp.sent[granny.User.ID]
	if len(g) != 1 || !strings.Contains(g[0].Title, "Петя") {
		t.Fatalf("granny: %+v", g)
	}
	e.mu.Lock()
	last := e.mails[len(e.mails)-1]
	e.mu.Unlock()
	if last.To != "granny@example.com" || !strings.Contains(last.Subject, "Петя") {
		t.Fatalf("e-mail channel: %+v", last)
	}

	// Opt-out works.
	granny.must(200, "PATCH", "/api/auth/me", map[string]any{"notify_digest": false})
	fp.sent = map[int64][]app.Notification{}
	e.app.SendDigest(context.Background())
	if len(fp.sent[granny.User.ID]) != 0 {
		t.Fatal("opted-out observer still notified")
	}
}

func TestDigestSchedule(t *testing.T) {
	e := newEnv(t)
	fp := &fakePush{sent: map[int64][]app.Notification{}}
	e.app.Notifier = fp
	f := e.family(t)
	ctx := context.Background()
	e.app.DigestIfDue(ctx)                                // first call only records the start (Wed 12:00)
	e.advance(4*24*time.Hour + 6*time.Hour - time.Minute) // Sun 17:59
	e.app.DigestIfDue(ctx)
	if len(fp.sent[f.child]) != 0 {
		t.Fatal("sent too early")
	}
	e.advance(time.Minute) // Sun 18:00
	e.app.DigestIfDue(ctx)
	e.advance(time.Minute)
	e.app.DigestIfDue(ctx)
	if len(fp.sent[f.child]) != 1 {
		t.Fatalf("digest sent %d times", len(fp.sent[f.child]))
	}
}
