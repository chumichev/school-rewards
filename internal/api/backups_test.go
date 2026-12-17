package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chumichev/school-rewards/internal/app"
	"github.com/chumichev/school-rewards/internal/db"
)

func TestBackupAndRestore(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	f.grade(t, map[string]any{"subject_id": f.math, "value": 5})
	dest := t.TempDir()

	// Enabling without a passphrase is refused.
	if r := f.admin.do("PUT", "/api/backups/settings", map[string]any{"enabled": true, "weekday": 0, "time": "03:00", "keep": 8,
		"targets": []map[string]any{{"type": "local", "path": dest}}}); r.code() != "passphrase_required" {
		t.Fatalf("no passphrase: %s", r.Body)
	}
	f.admin.must(200, "PUT", "/api/backups/settings", map[string]any{"enabled": true, "weekday": 0, "time": "03:00", "keep": 2, "passphrase": "family-backup-pass",
		"targets": []map[string]any{{"type": "local", "path": dest}}})
	var settings map[string]any
	f.admin.must(200, "GET", "/api/backups/settings", nil).decode(t, &settings)
	if settings["passphrase_set"] != true || strings.Contains(string(mustJSON(settings)), "family-backup-pass") {
		t.Fatalf("settings leak or miss passphrase: %v", settings)
	}

	var run struct {
		Status   string  `json:"status"`
		Filename *string `json:"filename"`
	}
	for i := 0; i < 3; i++ {
		f.admin.must(200, "POST", "/api/backups", nil).decode(t, &run)
		if run.Status != "ok" {
			t.Fatalf("run: %+v", run)
		}
		e.advance(1e9) // distinct file names
	}
	var names []string
	f.admin.must(200, "GET", "/api/backups/targets/0/archives", nil).decode(t, &names)
	if len(names) != 2 {
		t.Fatalf("rotation kept %d", len(names))
	}
	// Children and parents can't touch backups.
	e.client().login("masha", "1234").must(403, "POST", "/api/backups", nil)

	// Add a grade after the backup, then restore: it must disappear.
	f.grade(t, map[string]any{"subject_id": f.math, "value": 2})
	archive, _ := os.ReadFile(filepath.Join(dest, names[1]))
	r := uploadRestore(t, f.admin, archive, "wrong-pass")
	if r.Status != 400 {
		t.Fatalf("wrong passphrase accepted: %d %s", r.Status, r.Body)
	}
	var restarted atomic.Bool
	e.app.Restart = func() { restarted.Store(true) }
	if r := uploadRestore(t, f.admin, archive, "family-backup-pass"); r.Status != 202 {
		t.Fatalf("restore: %d %s", r.Status, r.Body)
	}
	applied, err := app.ApplyPendingRestore(e.app.DataDir)
	if err != nil || !applied {
		t.Fatalf("apply: %v %v", applied, err)
	}
	d, err := db.Open(filepath.Join(e.app.DataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM grades`).Scan(&n)
	if n != 1 {
		t.Fatalf("restored db has %d grades, want 1", n)
	}
	_ = restarted.Load() // restart runs asynchronously after the reply
}

func TestBackupFailureAlertsAdmin(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	f.admin.must(200, "PUT", "/api/settings/smtp", map[string]any{"host": "smtp.example.com", "port": 587})
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, []byte("x"), 0o600)
	f.admin.must(200, "PUT", "/api/backups/settings", map[string]any{"enabled": true, "weekday": 0, "time": "03:00", "keep": 8, "passphrase": "family-backup-pass",
		"targets": []map[string]any{{"type": "local", "path": filepath.Join(blocker, "sub")}}})
	var run struct {
		Status string `json:"status"`
	}
	f.admin.must(200, "POST", "/api/backups", nil).decode(t, &run)
	if run.Status != "failed" {
		t.Fatalf("status %s", run.Status)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.mails) == 0 || !strings.Contains(e.mails[len(e.mails)-1].Subject, "Резервная копия") {
		t.Fatalf("admin not alerted: %+v", e.mails)
	}
}

func uploadRestore(t *testing.T, c *client, archive []byte, pass string) resp {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("passphrase", pass)
	fw, _ := mw.CreateFormFile("file", "backup.tar.gz.age")
	fw.Write(archive)
	mw.Close()
	req, _ := http.NewRequest("POST", c.e.srv.URL+"/api/backups/restore", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, b}
}
