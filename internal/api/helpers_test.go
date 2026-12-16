package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chumichev/school-rewards/internal/app"
	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/db"
	"github.com/chumichev/school-rewards/internal/mailer"
	"github.com/chumichev/school-rewards/internal/secrets"
)

type env struct {
	t     *testing.T
	srv   *httptest.Server
	app   *app.App
	now   time.Time
	mu    sync.Mutex
	mails []mailer.Message
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	box, _ := secrets.New(make([]byte, 32))
	loc, _ := time.LoadLocation("Europe/Moscow")
	e := &env{t: t, now: time.Date(2026, 12, 16, 12, 0, 0, 0, loc)}
	clk := clock.New(loc)
	clk.Now = func() time.Time { e.mu.Lock(); defer e.mu.Unlock(); return e.now }
	a := app.New(d, clk, box, dir)
	a.MailSender = func(_ context.Context, _ mailer.Config, m mailer.Message) error {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.mails = append(e.mails, m)
		return nil
	}
	e.app = a
	static := fstest.MapFS{"index.html": {Data: []byte("<html>spa</html>")}}
	e.srv = httptest.NewServer(New(a, static, "", false, Services{}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) advance(d time.Duration) { e.mu.Lock(); e.now = e.now.Add(d); e.mu.Unlock() }

// client is one browser: cookie jar + CSRF token.
type client struct {
	e    *env
	http *http.Client
	csrf string
	User *app.User
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

type resp struct {
	Status int
	Body   []byte
}

func (r resp) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

func (r resp) code() string {
	var b errorBody
	json.Unmarshal(r.Body, &b)
	return b.Error.Code
}

func (c *client) do(method, path string, body any) resp {
	c.e.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	return resp{res.StatusCode, buf.Bytes()}
}

func (c *client) must(status int, method, path string, body any) resp {
	c.e.t.Helper()
	r := c.do(method, path, body)
	if r.Status != status {
		c.e.t.Fatalf("%s %s: status %d, want %d: %s", method, path, r.Status, status, r.Body)
	}
	return r
}

func (c *client) signedIn(r resp) *client {
	var me meResponse
	r.decode(c.e.t, &me)
	c.csrf, c.User = me.CSRF, me.User
	return c
}

func (c *client) login(login, password string) *client {
	c.e.t.Helper()
	return c.signedIn(c.must(200, "POST", "/api/auth/login", map[string]string{"login": login, "password": password}))
}

// setupFamily runs the wizard: admin, one child "Маша" (PIN 1234), math 1.5 and PE 0.5.
func (e *env) setupFamily() (admin *client) {
	admin = e.client()
	return admin.signedIn(admin.must(201, "POST", "/api/setup", map[string]any{
		"admin":    map[string]string{"name": "Павел", "email": "pavel@example.com", "password": "secret-pass"},
		"currency": "🧸",
		"children": []map[string]string{{"name": "Маша", "login": "masha", "pin": "1234"}},
		"subjects": []map[string]any{{"name": "Математика", "weight": 1.5}, {"name": "Физкультура", "weight": 0.5}},
	}))
}

func (e *env) lastMailLink(t *testing.T) string {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.mails) == 0 {
		t.Fatal("no mail sent")
	}
	text := e.mails[len(e.mails)-1].Text
	i := strings.Index(text, "http")
	j := strings.IndexAny(text[i:], "\n ")
	return text[i : i+j]
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
